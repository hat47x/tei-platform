package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// reissueFixture builds a catalog where a selected plugin requires a capability
// that only an unselected vendor provides, so the lock records that vendor only
// through the scoped resolution.
func reissueFixture(t *testing.T) (plugin.Catalog, environment.Environment) {
	t.Helper()
	vendor := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.solo"),
		Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.only"),
		}},
	}
	needy := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.only"),
		}},
	}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
	}
	return plugin.Catalog{Plugins: []plugin.Definition{vendor, needy}}, env
}

// A lock created through the scoped path survives reissue through the scoped
// path: the capability requirement's answer is rebuilt identically, so the
// reissue returns the existing lock instead of refusing it.
func TestScopedReissueSurvivesACapabilityRequirement(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	reissued, err := catalog.ReissueLockScoped([]environment.Environment{env}, lock)
	if err != nil {
		t.Fatalf("reissue refused a lock that the same resolution would rebuild: %v", err)
	}
	if len(reissued.Environments) != 1 || len(reissued.Environments[0].Plugins) != 2 {
		t.Fatalf("the reissued lock lost its pins: %+v", reissued.Environments)
	}
}

// The unscoped rebuild would resolve only the directly named dependencies and
// find different pins, so reissuing a capability-bearing lock through it is
// refused. This is the asymmetry the scoped reissue removes.
func TestUnscopedReissueRefusesACapabilityBearingLock(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	if _, err := plugin.ReissueLock(catalog, []environment.Environment{env}, lock); err == nil {
		t.Fatal("the unscoped rebuild must not accept a capability-bearing lock")
	}
}

// Reissue still refuses when the resolution itself changed: the vendor that
// filled the need disappeared, so the pins would be different.
func TestScopedReissueStillRefusesAChangedResolution(t *testing.T) {
	catalog, env := reissueFixture(t)
	lock, err := catalog.BuildLockScoped([]environment.Environment{env})
	if err != nil {
		t.Fatalf("build lock: %v", err)
	}
	var withoutVendor []plugin.Definition
	for _, p := range catalog.Plugins {
		if p.ID != "tei.observer.solo" {
			withoutVendor = append(withoutVendor, p)
		}
	}
	changed := plugin.Catalog{Plugins: withoutVendor}
	if _, err := changed.ReissueLockScoped([]environment.Environment{env}, lock); err == nil {
		t.Fatal("reissuing a lock whose resolution changed must still be refused")
	}
}
