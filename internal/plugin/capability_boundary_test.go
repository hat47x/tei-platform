package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// boundaryFixture builds a catalog where the same capability is offered by two
// vendors at different versions. The rule that decides the winner must be
// observable, not inferred.
func boundaryFixture(t *testing.T) (plugin.Definition, plugin.Definition, plugin.Catalog, plugin.CapabilityRequirement) {
	t.Helper()
	vendorA := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.vendor.a"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.boundary"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	vendorB := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.vendor.b"),
		Version: "3.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.boundary"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.boundary"),
	}
	root := plugin.Definition{
		ID:                   core.MustCanonicalID("tei.runtime.root"),
		Version:              "1.0.0",
		Runtime:              plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{requirement},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{vendorA, vendorB, root}}
	return vendorA, vendorB, catalog, requirement
}

func boundaryEnv(t *testing.T, selected ...core.CanonicalID) environment.Environment {
	t.Helper()
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	for _, id := range selected {
		env.Plugins = append(env.Plugins, environment.ExtensionRequirement{ID: id, CompatibleMajor: 1})
	}
	return env
}

// The boundary is unique: WITHOUT an environment selection, the newest version
// wins even if an earlier id would sort first. WITH an environment selection,
// the named vendor wins even if its version is older. Both rules are visible in
// the resolved set, so a reader does not have to guess which one applied.
func TestCapabilityBoundaryIsUniquePerRule(t *testing.T) {
	vendorA, vendorB, catalog, _ := boundaryFixture(t)

	// Rule 2 (no environment selection of a provider): the newest version wins.
	envWithout := boundaryEnv(t, core.MustCanonicalID("tei.runtime.root"))
	resolvedWithout, err := catalog.ResolveEnvironmentScoped(envWithout)
	if err != nil {
		t.Fatalf("resolve without selection: %v", err)
	}
	foundNewer := false
	for _, identity := range resolvedWithout.Plugins {
		if identity.ID == vendorB.ID {
			foundNewer = true
		}
	}
	if !foundNewer {
		t.Fatalf("without a selection, the newest version must win: %+v", resolvedWithout.Plugins)
	}

	// Rule 1 (with an environment selection): the named vendor wins even though
	// its version is older.
	envWith := boundaryEnv(t, core.MustCanonicalID("tei.runtime.root"), vendorA.ID)
	resolvedWith, err := catalog.ResolveEnvironmentScoped(envWith)
	if err != nil {
		t.Fatalf("resolve with selection: %v", err)
	}
	foundNamed := false
	for _, identity := range resolvedWith.Plugins {
		if identity.ID == vendorA.ID {
			foundNamed = true
		}
	}
	if !foundNamed {
		t.Fatalf("with a selection, the named vendor must win: %+v", resolvedWith.Plugins)
	}
}

// Two vendors offering the SAME capability at the SAME version cannot be told
// apart, so the resolution stops rather than picking one.
func TestCapabilityBoundaryStopsOnIdenticalVersions(t *testing.T) {
	_, _, catalog, _ := boundaryFixture(t)
	twin := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.vendor.c"),
		Version: "3.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.boundary"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	catalog.Plugins = append(catalog.Plugins, twin)
	env := boundaryEnv(t, core.MustCanonicalID("tei.runtime.root"))
	if _, err := catalog.ResolveEnvironmentScoped(env); err == nil {
		t.Fatal("two candidates at the same version must stop the resolution")
	}
}

// A capability nobody provides is refused, and the refusal names the capability
// requirement so a reader can find the declaration rather than searching the
// catalog.
func TestCapabilityBoundaryRefusalNamesTheCapability(t *testing.T) {
	_, _, catalog, _ := boundaryFixture(t)
	absent := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.absent"),
	}
	needy := plugin.Definition{
		ID:                   core.MustCanonicalID("tei.runtime.needy"),
		Version:              "1.0.0",
		Runtime:              plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{absent},
	}
	catalog.Plugins = append(catalog.Plugins, needy)
	env := boundaryEnv(t, needy.ID)
	_, err := catalog.ResolveEnvironmentScoped(env)
	if err == nil {
		t.Fatal("a capability nobody provides must be refused")
	}
	if !strings.Contains(err.Error(), "database.absent") {
		t.Fatalf("the refusal does not name the capability: %v", err)
	}
}
