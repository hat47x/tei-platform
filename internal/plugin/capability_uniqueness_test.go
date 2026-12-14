package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// uniquenessFixture builds a catalog where a capability is offered by three
// vendors. The named vendor has the OLDEST version, and a newer vendor exists
// that the environment does NOT select. This is the environment where both
// rules could compete: the named vendor is Rule 1's answer, the newer one is
// Rule 2's.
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

// A requirement declared by a plugin the environment selects resolves to the
// environment's named vendor, even though a newer unselected vendor exists. The
// answer is unique: exactly one of the two rules decides, and the resolved set
// does not contain both.
func TestCapabilitySelectionIsUniqueWhenBothRulesApply(t *testing.T) {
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

// The same catalog without the environment naming a vendor resolves to the
// newer one. The two rules give different answers for different environments,
// and each answer is unique for its environment.
func TestCapabilitySelectionChangesOnlyWhenTheEnvironmentChanges(t *testing.T) {
	catalog, requirement := uniquenessFixture(t)
	needy := plugin.Definition{
		ID:                   core.MustCanonicalID("tei.runtime.needy"),
		Version:              "1.0.0",
		Runtime:              plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{requirement},
	}
	catalog.Plugins = append(catalog.Plugins, needy)

	// The environment selects the needy plugin but does NOT name a vendor.
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: needy.ID, CompatibleMajor: 1},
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
	if newerCount != 1 {
		t.Fatalf("without a named vendor, the newest version must appear exactly once: %+v", resolved.Plugins)
	}
	if namedCount != 0 {
		t.Fatalf("the older named vendor must not appear: %+v", resolved.Plugins)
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
		t.Fatalf("the newest vendor must be in its lock: %+v", lockNewer.Environments)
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
