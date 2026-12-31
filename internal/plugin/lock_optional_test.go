package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// lockFixture builds a catalog with one optional capability provider and one
// environment that selects the needy plugin.
func lockFixture(t *testing.T) (plugin.Definition, plugin.Definition, plugin.Catalog, environment.Environment) {
	t.Helper()
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.absent"),
		}},
	}
	needy := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind:     plugin.CapabilityObservationProvider,
			ID:       core.MustCanonicalID("observation.absent"),
			Optional: true,
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider, needy}}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: needy.ID, CompatibleMajor: 1}}
	return provider, needy, catalog, env
}

func lockContains(l plugin.Lock, envID core.CanonicalID, pluginID core.CanonicalID) bool {
	for _, el := range l.Environments {
		if el.Environment != envID {
			continue
		}
		for _, p := range el.Plugins {
			if p.ID == pluginID {
				return true
			}
		}
	}
	return false
}

// The lock records the environment's ACTUAL resolution. An optional dependency
// that this environment satisfies joins the lock; one that this environment does
// not satisfy stays out. Both locks are correct for their environment.
func TestLockRecordsTheActualOptionalDependencyState(t *testing.T) {
	provider, needy, catalog, env := lockFixture(t)

	// Environment A selects only the needy plugin: the optional dependency is
	// unfilled, so the lock holds only the needy plugin.
	lockA, err := plugin.BuildLock(catalog, []environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock A: %v", err)
	}
	if !lockContains(lockA, env.ID, needy.ID) {
		t.Fatalf("the needy plugin is missing from lock A: %+v", lockA.Environments)
	}
	if lockContains(lockA, env.ID, provider.ID) {
		t.Fatal("the unfilled optional dependency must not join the lock")
	}

	// Environment B also selects the provider: the optional dependency is
	// filled, so the lock holds both.
	envB := environment.Environment{ID: core.MustCanonicalID("staging")}
	envB.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: provider.ID, CompatibleMajor: 1},
	}
	lockB, err := plugin.BuildLock(catalog, []environment.Environment{envB})
	if err != nil {
		t.Fatalf("build lock B: %v", err)
	}
	if !lockContains(lockB, envB.ID, needy.ID) || !lockContains(lockB, envB.ID, provider.ID) {
		t.Fatalf("lock B must hold both plugins: %+v", lockB.Environments)
	}

	// The two locks differ because the environments differ. Neither is wrong.
	// The lock is a record of what THIS environment resolved, not a claim that
	// the closure is the same everywhere.
}

// ReissueLock is the guard that makes the lock trustworthy across
// regeneration: if the environment's resolution changed (for example, a
// provider was removed), reissuing is refused rather than silently rewritten.
func TestReissueLockRefusesAChangedOptionalDependencyState(t *testing.T) {
	provider, needy, catalog, env := lockFixture(t)

	// Build the lock while the optional dependency IS satisfied.
	full := catalog
	envFull := environment.Environment{ID: env.ID}
	envFull.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: provider.ID, CompatibleMajor: 1},
	}
	lock, err := plugin.BuildLock(full, []environment.Environment{envFull})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}

	// Remove the provider: regeneration would resolve differently.
	var withoutProvider []plugin.Definition
	for _, p := range catalog.Plugins {
		if p.ID != provider.ID {
			withoutProvider = append(withoutProvider, p)
		}
	}
	changedCatalog := plugin.Catalog{Plugins: withoutProvider}
	if _, err := plugin.ReissueLock(changedCatalog, []environment.Environment{envFull}, lock, nil); err == nil {
		t.Fatal("reissuing a lock whose provider disappeared must be refused")
	}
	// An environment that still resolves, but to other pins, is refused by the
	// comparison with the previous lock.
	_, err = plugin.ReissueLock(changedCatalog, []environment.Environment{env}, lock, nil)
	if !plugin.IsLockMismatch(err) || !strings.Contains(err.Error(), "change Runtime pins") {
		t.Fatalf("reissuing a lock whose resolution changed: %v", err)
	}
}
