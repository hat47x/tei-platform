package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// uniquenessFixture builds a catalog where two vendors offer a capability: an
// older one and a newer one.
func uniquenessFixture(t *testing.T) (plugin.Catalog, plugin.CapabilityRequirement) {
	t.Helper()
	vendorNamed := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.named"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.unique"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	vendorNewer := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.newer"),
		Version: "4.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.unique"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.unique"),
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{vendorNamed, vendorNewer}}
	return catalog, requirement
}

// The vendor the environment names fills the need, and a newer vendor it does
// not name stays out of the set.
func TestANewerUnnamedVendorStaysOut(t *testing.T) {
	catalog, requirement := uniquenessFixture(t)
	needy := plugin.Definition{
		ID:                   core.MustCanonicalID("tei.runtime.needy"),
		Version:              "1.0.0",
		Runtime:              plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{requirement},
	}
	catalog.Plugins = append(catalog.Plugins, needy)

	// The environment selects the needy plugin AND names the older vendor.
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: core.MustCanonicalID("tei.database.named"), CompatibleMajor: 1},
	}
	resolved, err := catalog.ResolveEnvironmentScoped(env)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	namedCount, newerCount := 0, 0
	for _, identity := range resolved.Plugins {
		if identity.ID == core.MustCanonicalID("tei.database.named") {
			namedCount++
		}
		if identity.ID == core.MustCanonicalID("tei.database.newer") {
			newerCount++
		}
	}
	if namedCount != 1 {
		t.Fatalf("the named vendor must appear exactly once: %+v", resolved.Plugins)
	}
	if newerCount != 0 {
		t.Fatalf("the newer unselected vendor must not appear: %+v", resolved.Plugins)
	}
}

// The lock records the environment's own answer, so two environments that
// resolve the same capability differently produce locks with different content.
// Both locks are correct; neither is a stale copy of the other.
func TestCapabilitySelectionLocksReflectEachEnvironment(t *testing.T) {
	catalog, requirement := uniquenessFixture(t)
	needy := plugin.Definition{
		ID:                   core.MustCanonicalID("tei.runtime.needy"),
		Version:              "1.0.0",
		Runtime:              plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{requirement},
	}
	catalog.Plugins = append(catalog.Plugins, needy)

	named := core.MustCanonicalID("tei.database.named")
	newer := core.MustCanonicalID("tei.database.newer")
	envNamed := environment.Environment{ID: core.MustCanonicalID("development")}
	envNamed.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: named, CompatibleMajor: 1},
	}
	envNewer := environment.Environment{ID: core.MustCanonicalID("staging")}
	envNewer.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
		{ID: newer, CompatibleMajor: 4},
	}

	lockNamed, err := catalog.BuildLockScoped([]environment.Environment{envNamed})
	if err != nil {
		t.Fatalf("lock named: %v", err)
	}
	lockNewer, err := catalog.BuildLockScoped([]environment.Environment{envNewer})
	if err != nil {
		t.Fatalf("lock newer: %v", err)
	}
	if !lockHas(lockNamed, envNamed.ID, named) {
		t.Fatalf("the named vendor must be in its lock: %+v", lockNamed.Environments)
	}
	if !lockHas(lockNewer, envNewer.ID, newer) {
		t.Fatalf("the newer vendor must be in its lock: %+v", lockNewer.Environments)
	}
}

func lockHas(l plugin.Lock, envID core.CanonicalID, pluginID core.CanonicalID) bool {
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
