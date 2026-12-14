package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// optLockFixture builds a package with one required capability requirement and
// one optional one, plus a catalog that satisfies the required one only.
func optLockFixture(t *testing.T) (plugin.Definition, plugin.Catalog) {
	t.Helper()
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:              plugin.CapabilityDatabaseProvider,
			ID:                core.MustCanonicalID("database.present"),
			DatabaseProviders: []environment.DatabaseProvider{environment.ProviderPostgres},
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider}}
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{
			{
				Kind:     plugin.CapabilityDatabaseProvider,
				ID:       core.MustCanonicalID("database.present"),
				Optional: false,
			},
			{
				Kind:     plugin.CapabilityObservationProvider,
				ID:       core.MustCanonicalID("observation.absent"),
				Optional: true,
			},
		},
	}
	catalog.Plugins = append(catalog.Plugins, definition)
	return definition, catalog
}

func containsIdentity(set plugin.ResolvedSet, id core.CanonicalID) bool {
	for _, identity := range set.Plugins {
		if identity.ID == id {
			return true
		}
	}
	return false
}

// An unsatisfied OPTIONAL dependency does not stop the resolution: the package
// runs without it, and the caller gains less. An unsatisfied REQUIRED dependency
// still stops everything.
func TestOptionalDependencyDoesNotStopTheResolution(t *testing.T) {
	definition, catalog := optLockFixture(t)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: definition.ID, CompatibleMajor: 1}}
	resolved, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition})
	if err != nil {
		t.Fatalf("an unsatisfied optional dependency must not stop the resolution: %v", err)
	}
	if !containsIdentity(resolved, definition.ID) {
		t.Fatalf("the needy plugin is missing: %+v", resolved.Plugins)
	}
	if !containsIdentity(resolved, core.MustCanonicalID("tei.database.present")) {
		t.Fatalf("the required dependency is missing: %+v", resolved.Plugins)
	}
	// The unfilled optional dependency contributes nothing.
	if containsIdentity(resolved, core.MustCanonicalID("tei.runtime.absent")) {
		t.Fatal("the unfilled optional dependency must not join the resolved set")
	}
}

// A satisfied optional dependency joins the resolved set, because the package
// actually uses it in this environment.
func TestOptionalDependencySatisfiedJoinsTheResolvedSet(t *testing.T) {
	definition, catalog := optLockFixture(t)
	// Add the provider the optional dependency names.
	observer := plugin.Definition{
		ID:      core.MustCanonicalID("tei.observer.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityObservationProvider,
			ID:   core.MustCanonicalID("observation.absent"),
		}},
	}
	catalog.Plugins = append(catalog.Plugins, observer)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: definition.ID, CompatibleMajor: 1}}
	resolved, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !containsIdentity(resolved, observer.ID) {
		t.Fatalf("the satisfied optional dependency is missing: %+v", resolved.Plugins)
	}
}

// An unsatisfied REQUIRED dependency still stops the resolution: the same code
// path, the opposite decision.
func TestRequiredDependencyStillStopsTheResolution(t *testing.T) {
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.present"),
		}},
	}
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind:     plugin.CapabilityDatabaseProvider,
			ID:       core.MustCanonicalID("database.absent"),
			Optional: false,
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider, definition}}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: definition.ID, CompatibleMajor: 1}}
	if _, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition}); err == nil {
		t.Fatal("an unsatisfied required dependency must stop the resolution")
	}
}

// The rule is visible in the diagnostic when the required dependency is refused:
// it names the capability and the plugin, not a generic failure.
func TestRequiredDependencyRefusalNamesTheCapability(t *testing.T) {
	provider := plugin.Definition{
		ID:      core.MustCanonicalID("tei.database.present"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.present"),
		}},
	}
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.needy"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind:     plugin.CapabilityDatabaseProvider,
			ID:       core.MustCanonicalID("database.absent"),
			Optional: false,
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{provider, definition}}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: definition.ID, CompatibleMajor: 1}}
	_, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition})
	if err == nil {
		t.Fatal("an unsatisfied required dependency must be refused")
	}
	if !strings.Contains(err.Error(), "database.absent") {
		t.Fatalf("the refusal does not name the capability: %v", err)
	}
}

// The resolution is deterministic: the same environment and catalog yield the
// same resolved set.
func TestOptionalDependencyResolutionIsDeterministic(t *testing.T) {
	definition, catalog := optLockFixture(t)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: definition.ID, CompatibleMajor: 1}}
	first, firstErr := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition})
	second, secondErr := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{definition})
	if (firstErr == nil) != (secondErr == nil) {
		t.Fatalf("unstable error: %v vs %v", firstErr, secondErr)
	}
	if len(first.Plugins) != len(second.Plugins) {
		t.Fatalf("unstable resolved set: %+v vs %+v", first.Plugins, second.Plugins)
	}
	for i := range first.Plugins {
		if first.Plugins[i] != second.Plugins[i] {
			t.Fatalf("unstable order at %d", i)
		}
	}
}
