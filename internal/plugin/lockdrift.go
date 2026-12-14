package plugin

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
)

// LockDriftKind classifies one difference between the Plugin Lock a caller
// recorded and the selection the current declaration resolves to.
type LockDriftKind string

const (
	// LockDriftEnvironmentMissing means the lock has no entry for the compared
	// environment. Nothing in the lock can describe that environment, so the
	// rest of the comparison has no pinned side.
	LockDriftEnvironmentMissing LockDriftKind = "lock-environment-missing"
	// LockDriftPluginUnavailable means a plugin the lock pins is not in the
	// catalogue at the pinned identity. The lock cannot be used as it stands.
	LockDriftPluginUnavailable LockDriftKind = "locked-plugin-not-in-catalog"
	// LockDriftVersionMoved means the lock pins one version and the current
	// declaration resolves the same plugin to another version.
	LockDriftVersionMoved LockDriftKind = "plugin-version-moved"
	// LockDriftNotSelected means the lock pins a plugin the current declaration
	// no longer selects.
	LockDriftNotSelected LockDriftKind = "plugin-not-selected"
	// LockDriftNotLocked means the current declaration selects a plugin the
	// lock does not pin.
	LockDriftNotLocked LockDriftKind = "plugin-not-locked"
	// LockDriftFingerprintMoved means the same plugin identity has a different
	// definition fingerprint than the lock recorded.
	LockDriftFingerprintMoved LockDriftKind = "plugin-fingerprint-moved"
	// LockDriftArtifactDigestMoved means the same plugin identity has a
	// different artifact digest than the lock recorded.
	LockDriftArtifactDigestMoved LockDriftKind = "plugin-artifact-digest-moved"
	// LockDriftSelectionUnresolved means the current declaration cannot resolve
	// a selection at all, so no current side exists to compare against.
	LockDriftSelectionUnresolved LockDriftKind = "current-selection-unresolved"
)

// LockDrift is one difference between a recorded Plugin Lock and the current
// declaration's selection, with both values named where a value exists.
type LockDrift struct {
	Kind   LockDriftKind    `json:"kind"`
	Plugin core.CanonicalID `json:"plugin,omitempty"`
	// LockedVersion and CurrentVersion are filled for a version difference.
	LockedVersion  string `json:"lockedVersion,omitempty"`
	CurrentVersion string `json:"currentVersion,omitempty"`
	// LockedFingerprint and CurrentFingerprint are filled for a definition
	// fingerprint difference.
	LockedFingerprint  string `json:"lockedFingerprint,omitempty"`
	CurrentFingerprint string `json:"currentFingerprint,omitempty"`
	// LockedArtifactDigest and CurrentArtifactDigest are filled for an artifact
	// digest difference.
	LockedArtifactDigest  string `json:"lockedArtifactDigest,omitempty"`
	CurrentArtifactDigest string `json:"currentArtifactDigest,omitempty"`
	// Reason explains a difference that has no pair of values, such as a
	// resolution failure.
	Reason string `json:"reason,omitempty"`
}

// LockSummary describes the recorded side of the comparison.
type LockSummary struct {
	FormatVersion int `json:"formatVersion"`
	// Environments is the number of environment entries in the whole lock.
	Environments int `json:"environments"`
	// Plugins is the number of plugins the lock pins for the compared
	// environment. It is nil when the lock has no entry for that environment.
	Plugins *int `json:"plugins,omitempty"`
}

// SelectionSummary describes the current-declaration side.
type SelectionSummary struct {
	// Resolved is false when the declaration's selection could not be resolved.
	Resolved bool `json:"resolved"`
	Plugins  int  `json:"plugins"`
}

// LockDriftReport compares a Plugin Lock with the current declaration's
// selection for one environment. Status is "current" only when no difference
// was found; it is not a runtime check.
type LockDriftReport struct {
	Environment core.CanonicalID `json:"environment"`
	Status      string           `json:"status"`
	Locked      LockSummary      `json:"locked"`
	Current     SelectionSummary `json:"current"`
	Drifts      []LockDrift      `json:"drifts"`
	Note        string           `json:"note"`
	Unchecked   []string         `json:"unchecked"`
}

// Status values for LockDriftReport.
const (
	LockStatusCurrent    = "current"
	LockStatusStale      = "stale"
	LockStatusUnresolved = "unresolved"
)

// CompareLockWithSelection compares a recorded Plugin Lock with the selection
// the current declaration resolves to for one environment.
//
// It reads the catalogue and the declaration; it does not issue a lock,
// resolve twice, load a plugin, or decide whether the difference is an
// incident. The current side is resolved through the same scoped resolution
// that issues locks (ResolveEnvironmentScoped), so the comparison and the lock
// cannot disagree about what the declaration selects.
//
// An unusable lock (wrong format, malformed) is refused rather than reported as
// a difference: there is nothing readable to compare. A lock that is readable
// but pins another catalogue or environment is a difference, because the reader
// can say what it pins.
func CompareLockWithSelection(catalog Catalog, env environment.Environment, lock Lock) (LockDriftReport, error) {
	if err := validatePluginLock(lock); err != nil {
		return LockDriftReport{}, err
	}
	report := LockDriftReport{
		Environment: env.ID,
		Status:      LockStatusCurrent,
		Locked: LockSummary{
			FormatVersion: lock.FormatVersion,
			Environments:  len(lock.Environments),
		},
		Note: "this comparison states differences between a recorded Plugin Lock and the selection the current declaration resolves to; it does not issue a lock, load a plugin, or observe what a host installed or enabled",
		Unchecked: []string{
			"whether a host loaded or enabled the pinned plugins",
			"whether a package or artifact exists for a pinned identity",
			"whether the declaration's resolution is what a deployment run actually used",
			"the lock's build-plan fingerprints and generation inputs are not compared",
		},
	}

	lockedEntry, hasLockedEntry := lock.environment(env.ID)
	if !hasLockedEntry {
		report.Drifts = append(report.Drifts, LockDrift{
			Kind:   LockDriftEnvironmentMissing,
			Reason: fmt.Sprintf("the lock has no entry for environment %s", env.ID),
		})
	} else {
		count := len(lockedEntry.Plugins)
		report.Locked.Plugins = &count
	}

	// One scoped resolution, the same one lock issuance uses.
	resolved, resolveErr := catalog.ResolveEnvironmentScoped(env)
	if resolveErr != nil {
		report.Current = SelectionSummary{Resolved: false}
		report.Drifts = append(report.Drifts, LockDrift{
			Kind:   LockDriftSelectionUnresolved,
			Reason: resolveErr.Error(),
		})
		// Even without a current selection, a locked identity missing from the
		// catalogue is a fact a reader can judge.
		if hasLockedEntry {
			for _, pinned := range lockedEntry.Plugins {
				if _, ok := exactDefinition(catalog.Plugins, Identity{ID: pinned.ID, Version: pinned.Version}); !ok {
					report.Drifts = append(report.Drifts, LockDrift{
						Kind: LockDriftPluginUnavailable, Plugin: pinned.ID,
						LockedVersion: pinned.Version,
						Reason:        "the locked plugin identity is not in the catalogue",
					})
				}
			}
		}
		report.Status = LockStatusUnresolved
		return report, nil
	}

	report.Current = SelectionSummary{Resolved: true, Plugins: len(resolved.Plugins)}
	selected := map[core.CanonicalID]Identity{}
	for _, ident := range resolved.Plugins {
		selected[ident.ID] = ident
	}

	if hasLockedEntry {
		for _, pinned := range lockedEntry.Plugins {
			definition, ok := exactDefinition(catalog.Plugins, Identity{ID: pinned.ID, Version: pinned.Version})
			if !ok {
				report.Drifts = append(report.Drifts, LockDrift{
					Kind: LockDriftPluginUnavailable, Plugin: pinned.ID,
					LockedVersion: pinned.Version,
					Reason:        "the locked plugin identity is not in the catalogue",
				})
				continue
			}
			current, selectedNow := selected[pinned.ID]
			if !selectedNow {
				report.Drifts = append(report.Drifts, LockDrift{
					Kind: LockDriftNotSelected, Plugin: pinned.ID,
					LockedVersion: pinned.Version,
					Reason:        "the current declaration no longer selects this plugin",
				})
				continue
			}
			if current.Version != pinned.Version {
				report.Drifts = append(report.Drifts, LockDrift{
					Kind: LockDriftVersionMoved, Plugin: pinned.ID,
					LockedVersion: pinned.Version, CurrentVersion: current.Version,
					Reason: "the current declaration resolves this plugin to another version",
				})
				continue
			}
			// Same identity: the definition and artifact can still have changed.
			if definitionFingerprint := DefinitionFingerprint(definition); definitionFingerprint != pinned.Fingerprint {
				report.Drifts = append(report.Drifts, LockDrift{
					Kind: LockDriftFingerprintMoved, Plugin: pinned.ID,
					LockedFingerprint: pinned.Fingerprint, CurrentFingerprint: definitionFingerprint,
					Reason: "the definition behind the same plugin identity changed",
				})
			}
			if pinned.ArtifactDigest != "" && definition.Artifact.Digest != pinned.ArtifactDigest {
				report.Drifts = append(report.Drifts, LockDrift{
					Kind: LockDriftArtifactDigestMoved, Plugin: pinned.ID,
					LockedArtifactDigest: pinned.ArtifactDigest, CurrentArtifactDigest: definition.Artifact.Digest,
					Reason: "the artifact behind the same plugin identity changed",
				})
			}
		}
	}
	for _, ident := range resolved.Plugins {
		if hasLockedEntry {
			locked := false
			for _, pinned := range lockedEntry.Plugins {
				if pinned.ID == ident.ID {
					locked = true
					break
				}
			}
			if locked {
				continue
			}
		}
		report.Drifts = append(report.Drifts, LockDrift{
			Kind: LockDriftNotLocked, Plugin: ident.ID, CurrentVersion: ident.Version,
			Reason: "the current declaration selects this plugin and the lock does not pin it",
		})
	}
	sortLockDrifts(report.Drifts)
	if len(report.Drifts) > 0 {
		report.Status = LockStatusStale
	}
	return report, nil
}

func sortLockDrifts(drifts []LockDrift) {
	sort.Slice(drifts, func(i, j int) bool {
		if drifts[i].Plugin != drifts[j].Plugin {
			return drifts[i].Plugin < drifts[j].Plugin
		}
		return drifts[i].Kind < drifts[j].Kind
	})
}
