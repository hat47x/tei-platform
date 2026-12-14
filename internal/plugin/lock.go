package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
)

const (
	// LockFormatVersion is the legacy/current unbound Runtime Plugin Lock
	// format. It is kept for compatibility with existing checked-in locks.
	LockFormatVersion = 2
	// BuildTraceLockFormatVersion adds a per-Plugin BuildPlan fingerprint so a
	// Runtime lock can trace the selected implementation back to exact build
	// inputs. A lock is upgraded to this format only when build provenance is
	// explicitly bound.
	BuildTraceLockFormatVersion = 3
	// CodegenLockFormatVersion adds generation-time Source pins.
	CodegenLockFormatVersion = 4
)

type LockedPlugin struct {
	ID                   core.CanonicalID `json:"id"`
	Version              string           `json:"version"`
	Fingerprint          string           `json:"fingerprint"`
	ArtifactDigest       string           `json:"artifactDigest,omitempty"`
	BuildPlanFingerprint string           `json:"buildPlanFingerprint,omitempty"`
}

type EnvironmentLock struct {
	Environment core.CanonicalID `json:"environment"`
	Plugins     []LockedPlugin   `json:"plugins"`
}

type Lock struct {
	FormatVersion    int                     `json:"formatVersion"`
	Environments     []EnvironmentLock       `json:"environments"`
	Generators       []LockedGenerator       `json:"generators,omitempty"`
	GenerationInputs []LockedGenerationInput `json:"generationInputs,omitempty"`
	extensions       map[string]json.RawMessage
}

func DefinitionFingerprint(d Definition) string {
	n := NormalizeDefinition(d)
	b, _ := json.Marshal(n)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func BuildLock(c Catalog, envs []environment.Environment) (Lock, error) {
	out := Lock{FormatVersion: LockFormatVersion}
	for _, env := range envs {
		r, err := c.ResolveEnvironment(env)
		if err != nil {
			return Lock{}, fmt.Errorf("environment %s: %w", env.ID, err)
		}
		el := EnvironmentLock{Environment: env.ID}
		for _, ident := range r.Plugins {
			def, ok := exactDefinition(c.Plugins, ident)
			if !ok {
				return Lock{}, fmt.Errorf("resolved plugin %s@%s disappeared from catalog", ident.ID, ident.Version)
			}
			el.Plugins = append(el.Plugins, LockedPlugin{ID: ident.ID, Version: ident.Version, Fingerprint: DefinitionFingerprint(def), ArtifactDigest: def.Artifact.Digest})
		}
		out.Environments = append(out.Environments, el)
	}
	sort.Slice(out.Environments, func(i, j int) bool { return out.Environments[i].Environment < out.Environments[j].Environment })
	return out, nil
}

// ReissueLock checks that regeneration would select the same Runtime pins
// before returning the existing lock, including any build evidence. Changed
// Runtime selections require an explicit lock update.
//
// Generation pins are not recreated by a Runtime rebuild, so they are kept
// only after each one is checked against the bytes that sources returns, with
// the same ResolveLockedGenerator and ResolveLockedGenerationInput used at
// generation time. A lock with generation pins and a nil sources is refused:
// returning it would present pins nobody verified as a fresh lock.
func ReissueLock(c Catalog, envs []environment.Environment, previous Lock, sources GenerationPinSource) (Lock, error) {
	if err := validatePluginLock(previous); err != nil {
		return Lock{}, err
	}
	rebuilt, err := BuildLock(c, envs)
	if err != nil {
		return Lock{}, err
	}
	return keepReissuedLock(rebuilt, previous, sources)
}

// keepReissuedLock carries the checks both reissue paths share: the rebuilt
// scope must still match the previous lock's scope, every environment's
// Runtime pins must be unchanged, and generation pins must be verified against
// the bytes that sources returns. It returns the previous lock unchanged on
// success, so a caller never re-emits pins nobody verified.
func keepReissuedLock(rebuilt Lock, previous Lock, sources GenerationPinSource) (Lock, error) {
	if len(rebuilt.Environments) != len(previous.Environments) {
		return Lock{}, lockMismatch("regeneration would change the Plugin Lock environment scope")
	}
	for _, current := range rebuilt.Environments {
		prior, ok := previous.environment(current.Environment)
		if !ok || !slices.EqualFunc(current.Plugins, prior.Plugins, func(want, pinned LockedPlugin) bool {
			// A Runtime-only rebuild cannot recreate build evidence. It is
			// retained only if the actual Runtime pins are unchanged.
			pinned.BuildPlanFingerprint = ""
			return want == pinned
		}) {
			return Lock{}, lockMismatch("regeneration would change Runtime pins for %s", current.Environment)
		}
	}
	if err := verifyGenerationPins(previous, sources); err != nil {
		return Lock{}, err
	}
	return previous, nil
}

func exactDefinition(defs []Definition, id Identity) (Definition, bool) {
	for _, d := range defs {
		if d.ID == id.ID && d.Version == id.Version {
			return d, true
		}
	}
	return Definition{}, false
}

func supportedLockFormatVersion(version int) bool {
	return version == LockFormatVersion || version == BuildTraceLockFormatVersion || version == CodegenLockFormatVersion
}

// InvalidLockError marks a Plugin Lock that cannot be used at all, as distinct
// from a lock that is well-formed but does not match this environment or catalog.
// The distinction is what lets a CLI return one exit code for the same bad input
// regardless of which command read it (#3184).
type InvalidLockError struct {
	Message string
}

func (e *InvalidLockError) Error() string { return e.Message }

// LockMismatchError marks a lock that is well formed but does not describe this
// environment or catalog: it names another environment, pins a version the
// catalog no longer has, or records fingerprints that diverge from the current
// definitions.
//
// It is deliberately NOT an InvalidLockError (#3184): the bytes are readable, so
// a reader can report what differs. It is still an input problem, not a
// planning outcome, because the caller can only fix it by supplying another
// lock. Mapping it separately lets every command answer it the same way
// (#3765).
type LockMismatchError struct {
	Message string
}

func (e *LockMismatchError) Error() string { return e.Message }

// IsLockMismatch reports whether err says the lock does not describe this
// workspace.
func IsLockMismatch(err error) bool {
	var mismatch *LockMismatchError
	return errors.As(err, &mismatch)
}

func lockMismatch(format string, args ...any) error {
	return &LockMismatchError{Message: fmt.Sprintf(format, args...)}
}

// IsInvalidLock reports whether err says the lock bytes themselves are unusable.
func IsInvalidLock(err error) bool {
	var invalid *InvalidLockError
	return errors.As(err, &invalid)
}

func invalidLock(format string, args ...any) error {
	return &InvalidLockError{Message: fmt.Sprintf(format, args...)}
}

func validateLockBuildTrace(lock Lock) error {
	for _, environmentLock := range lock.Environments {
		for _, locked := range environmentLock.Plugins {
			if locked.BuildPlanFingerprint == "" {
				continue
			}
			if lock.FormatVersion == LockFormatVersion {
				return fmt.Errorf(
					"plugin lock format %d cannot contain build plan fingerprint for %s@%s",
					lock.FormatVersion, locked.ID, locked.Version,
				)
			}
			if locked.ArtifactDigest == "" {
				return fmt.Errorf(
					"plugin lock build plan fingerprint for %s@%s requires an artifact digest",
					locked.ID, locked.Version,
				)
			}
			if err := validateHexFingerprint(
				"plugin lock build plan fingerprint for "+string(locked.ID)+"@"+locked.Version,
				locked.BuildPlanFingerprint,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePluginLock(lock Lock) error {
	if !supportedLockFormatVersion(lock.FormatVersion) {
		return invalidLock("unsupported plugin lock format %d", lock.FormatVersion)
	}
	if err := validateLockBuildTrace(lock); err != nil {
		return invalidLock("%s", err)
	}
	if err := validateCodegenPins(lock); err != nil {
		return invalidLock("%s", err)
	}
	return nil
}

func (l Lock) environment(id core.CanonicalID) (EnvironmentLock, bool) {
	for _, e := range l.Environments {
		if e.Environment == id {
			return e, true
		}
	}
	return EnvironmentLock{}, false
}

// EnvironmentLockFingerprint returns a stable fingerprint for the exact plugin
// identities and descriptor fingerprints pinned for one environment. Durable
// execution artifacts bind to this value rather than to a mutable catalog.
func EnvironmentLockFingerprint(l Lock, environmentID core.CanonicalID) (string, error) {
	if err := validatePluginLock(l); err != nil {
		return "", err
	}
	el, ok := l.environment(environmentID)
	if !ok {
		return "", fmt.Errorf("plugin lock has no environment %s", environmentID)
	}
	n := EnvironmentLock{Environment: el.Environment, Plugins: append([]LockedPlugin(nil), el.Plugins...)}
	sort.Slice(n.Plugins, func(i, j int) bool {
		if n.Plugins[i].ID != n.Plugins[j].ID {
			return n.Plugins[i].ID < n.Plugins[j].ID
		}
		return n.Plugins[i].Version < n.Plugins[j].Version
	})
	b, _ := json.Marshal(n)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func (c Catalog) ResolveEnvironmentWithLock(env environment.Environment, lock Lock) (ResolvedSet, error) {
	resolved, _, err := ResolveEnvironmentWithLockedDefinitions(c, env, lock)
	return resolved, err
}

// ResolveEnvironmentWithLockedDefinitions returns the checked definitions in
// resolved plugin order. Consumers must not select them again by ID and version
// from the original catalog. Nested data still belongs to the catalog.
func ResolveEnvironmentWithLockedDefinitions(c Catalog, env environment.Environment, lock Lock) (ResolvedSet, []Definition, error) {
	if err := validatePluginLock(lock); err != nil {
		return ResolvedSet{}, nil, err
	}
	el, ok := lock.environment(env.ID)
	if !ok {
		return ResolvedSet{}, nil, lockMismatch("plugin lock has no environment %s", env.ID)
	}
	var subset []Definition
	for _, lp := range el.Plugins {
		def, err := c.lockedDefinition(lp)
		if err != nil {
			return ResolvedSet{}, nil, err
		}
		if got := DefinitionFingerprint(def); got != lp.Fingerprint {
			return ResolvedSet{}, nil, lockMismatch("locked plugin %s@%s fingerprint diverged", lp.ID, lp.Version)
		}
		if lp.ArtifactDigest != def.Artifact.Digest {
			return ResolvedSet{}, nil, lockMismatch("locked plugin %s@%s artifact digest diverged", lp.ID, lp.Version)
		}
		subset = append(subset, def)
	}
	r, err := (Catalog{Plugins: subset, Bundles: c.Bundles}).ResolveEnvironment(env)
	if err != nil {
		return ResolvedSet{}, nil, lockMismatch("locked resolution for %s: %s", env.ID, err.Error())
	}
	if len(r.Plugins) != len(el.Plugins) {
		return ResolvedSet{}, nil, lockMismatch("plugin lock for %s contains a different plugin set than current requirements", env.ID)
	}
	for i := range r.Plugins {
		if r.Plugins[i].ID != el.Plugins[i].ID || r.Plugins[i].Version != el.Plugins[i].Version {
			return ResolvedSet{}, nil, lockMismatch("plugin lock for %s does not match current requirements", env.ID)
		}
	}
	return r, subset, nil
}

// lockedDefinition considers only the selected pin. A duplicate is ambiguous
// even if every declaration agrees. Compare all matches until a difference is
// found so the detail is independent of catalog order, without exposing hashes.
func (c Catalog) lockedDefinition(pin LockedPlugin) (Definition, error) {
	var def Definition
	var fingerprint string
	found := false
	for _, candidate := range c.Plugins {
		if candidate.ID != pin.ID || candidate.Version != pin.Version {
			continue
		}
		if !found {
			def, found = candidate, true
			continue
		}
		// Normalization sorts nested slices; don't rewrite duplicate inputs
		// just to explain why they were refused.
		if fingerprint == "" {
			fingerprint = DefinitionFingerprint(cloneBuildDefinition(def))
		}
		if DefinitionFingerprint(cloneBuildDefinition(candidate)) != fingerprint {
			return Definition{}, lockMismatch("locked plugin %s@%s is declared more than once with different definition fingerprints", pin.ID, pin.Version)
		}
	}
	if fingerprint != "" {
		return Definition{}, lockMismatch("locked plugin %s@%s is declared more than once with identical definition fingerprints", pin.ID, pin.Version)
	}
	if !found {
		return Definition{}, lockMismatch("locked plugin %s@%s is not available", pin.ID, pin.Version)
	}
	return def, nil
}
