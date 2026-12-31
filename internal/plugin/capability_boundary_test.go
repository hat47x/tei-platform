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

// Choosing between vendors is the environment's decision. Naming none is
// refused with the vendors to choose from, naming one is the answer, and naming
// both is refused as a duplicate.
func TestTheEnvironmentChoosesTheCapabilityProvider(t *testing.T) {
	vendorA, vendorB, catalog, _ := boundaryFixture(t)
	root := core.MustCanonicalID("tei.runtime.root")

	_, err := catalog.ResolveEnvironment(boundaryEnv(t, root))
	if plugin.ResolveCode(err) != plugin.DiagnosticNoCompatiblePlugin ||
		!strings.Contains(err.Error(), "tei.database.vendor.a, tei.database.vendor.b") {
		t.Fatalf("no vendor named: %v", err)
	}

	resolved, err := catalog.ResolveEnvironment(boundaryEnv(t, root, vendorA.ID))
	if err != nil || len(resolved.Plugins) != 2 {
		t.Fatalf("vendor a named: %v %+v", err, resolved.Plugins)
	}

	both := boundaryEnv(t, root, vendorA.ID)
	both.Plugins = append(both.Plugins, environment.ExtensionRequirement{ID: vendorB.ID, CompatibleMajor: 3})
	_, err = catalog.ResolveEnvironment(both)
	if plugin.ResolveCode(err) != plugin.DiagnosticDuplicateCapabilityProvider ||
		!strings.Contains(err.Error(), "tei.database.vendor.a, tei.database.vendor.b") {
		t.Fatalf("both vendors named: %v", err)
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
