package plugin

import (
	"fmt"
	"slices"
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
)

// definitionsSelectedBy returns the catalog definitions the environment's
// selection names. A capability requirement declared by one of them is a
// dependency of THIS environment; a requirement declared by a plugin the
// environment does not select is not.
//
// This is the boundary the product path integration exposed (§6): resolving a
// requirement declared by an unselected plugin would put an implementation the
// environment never asked for into its lock, and the lock would stop being a
// record of what THIS environment resolved.
func (c Catalog) definitionsSelectedBy(env environment.Environment) []Definition {
	selected := map[core.CanonicalID]bool{}
	for _, entry := range env.Plugins {
		selected[entry.ID] = true
	}
	for _, bundle := range env.Bundles {
		for _, b := range c.Bundles {
			if b.ID != bundle.ID {
				continue
			}
			for _, req := range b.Plugins {
				selected[req.Plugin] = true
			}
		}
	}
	var out []Definition
	for _, definition := range c.Plugins {
		if selected[definition.ID] {
			out = append(out, definition)
		}
	}
	return out
}

// ResolveEnvironmentScoped resolves an environment honoring the capability
// requirements its own selected plugins declare.
//
// This is the product path: only the requirements declared by plugins THIS
// environment selects are resolved. A requirement declared by an unselected
// plugin is not this environment's dependency.
func (c Catalog) ResolveEnvironmentScoped(env environment.Environment) (ResolvedSet, error) {
	return c.ResolveEnvironmentWithCapabilities(env, c.definitionsSelectedBy(env))
}

// BuildLockScoped builds a plugin lock whose recorded resolution honors the
// capability requirements the environment's own selected plugins declare.
//
// Each environment is resolved through ResolveEnvironmentScoped, so a lock is a
// record of what THAT environment resolved. A capability requirement declared
// by an unselected plugin never enters the lock.
func (c Catalog) BuildLockScoped(envs []environment.Environment) (Lock, error) {
	out := Lock{FormatVersion: LockFormatVersion}
	for _, env := range envs {
		resolved, err := c.ResolveEnvironmentScoped(env)
		if err != nil {
			return Lock{}, fmt.Errorf("environment %s: %w", env.ID, err)
		}
		el := EnvironmentLock{Environment: env.ID}
		for _, ident := range resolved.Plugins {
			def, ok := c.exactDefinitionByID(ident)
			if !ok {
				return Lock{}, fmt.Errorf("resolved plugin %s@%s disappeared from catalog", ident.ID, ident.Version)
			}
			el.Plugins = append(el.Plugins, LockedPlugin{
				ID:             ident.ID,
				Version:        ident.Version,
				Fingerprint:    DefinitionFingerprint(def),
				ArtifactDigest: def.Artifact.Digest,
			})
		}
		out.Environments = append(out.Environments, el)
	}
	sort.Slice(out.Environments, func(i, j int) bool { return out.Environments[i].Environment < out.Environments[j].Environment })
	return out, nil
}

// exactDefinitionByID finds the definition matching an identity exactly.
func (c Catalog) exactDefinitionByID(ident Identity) (Definition, bool) {
	for _, definition := range c.Plugins {
		if definition.ID == ident.ID && definition.Version == ident.Version {
			return definition, true
		}
	}
	return Definition{}, false
}

// ReissueLockScoped is the scoped counterpart of ReissueLock: it rebuilds each
// environment's resolution through ResolveEnvironmentScoped, so a lock that
// recorded a capability requirement's answer survives reissue. Rebuilding with
// the unscoped BuildLock would resolve only the directly named dependencies,
// find different pins, and refuse a lock that is still correct.
func (c Catalog) ReissueLockScoped(envs []environment.Environment, previous Lock) (Lock, error) {
	if err := validatePluginLock(previous); err != nil {
		return Lock{}, err
	}
	rebuilt, err := c.BuildLockScoped(envs)
	if err != nil {
		return Lock{}, err
	}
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
	return previous, nil
}

// UpdateRuntimeLockScoped replaces the Runtime resolution of a valid lock while
// retaining its generation pins and optional extensions.
func (c Catalog) UpdateRuntimeLockScoped(envs []environment.Environment, previous Lock) (Lock, error) {
	if err := validatePluginLock(previous); err != nil {
		return Lock{}, err
	}
	rebuilt, err := c.BuildLockScoped(envs)
	if err != nil {
		return Lock{}, err
	}
	for i := range rebuilt.Environments {
		current := &rebuilt.Environments[i]
		prior, ok := previous.environment(current.Environment)
		if !ok {
			continue
		}
		for j := range current.Plugins {
			pin := &current.Plugins[j]
			for _, old := range prior.Plugins {
				buildPlan := old.BuildPlanFingerprint
				old.BuildPlanFingerprint = ""
				if *pin == old {
					pin.BuildPlanFingerprint = buildPlan
					break
				}
			}
		}
	}
	previous.Environments = rebuilt.Environments
	return previous, nil
}
