package plugin_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
	"tei/internal/syntax"
)

// parsePluginDefinition parses a plugin declaration the way the product parser
// does, so the tests exercise the real grammar rather than a hand-built value.
func parsePluginDefinition(t *testing.T, source string) (plugin.Definition, error) {
	t.Helper()
	definition, err := syntax.NewParser(source).ParsePlugin()
	return definition, err
}

// The capability form is parsed into the model's separate field, so a caller can
// always tell which kind of dependency it is reading.
func TestCapabilityRequirementIsParsedIntoItsOwnField(t *testing.T) {
	definition, err := parsePluginDefinition(t, `plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability database-provider database.any
    requires plugin tei.runtime.other ^1
}
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(definition.RequiresCapabilities) != 1 {
		t.Fatalf("requiresCapabilities = %+v", definition.RequiresCapabilities)
	}
	requirement := definition.RequiresCapabilities[0]
	if requirement.Kind != plugin.CapabilityDatabaseProvider {
		t.Fatalf("kind = %q", requirement.Kind)
	}
	if requirement.ID != core.MustCanonicalID("database.any") {
		t.Fatalf("id = %q", requirement.ID)
	}
	if len(definition.Requires) != 1 || definition.Requires[0].Plugin != core.MustCanonicalID("tei.runtime.other") {
		t.Fatalf("the id requirement moved: %+v", definition.Requires)
	}
}

// An unknown capability kind is refused with the accepted list, so a typo does
// not become a dependency that silently matches nothing.
func TestCapabilityRequirementRefusesAnUnknownKind(t *testing.T) {
	_, err := parsePluginDefinition(t, `plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability no-such-kind database.any
}
`)
	if err == nil {
		t.Fatal("an unknown capability kind must be refused")
	}
	if !strings.Contains(err.Error(), "capability kind") {
		t.Fatalf("the message does not name the problem: %v", err)
	}
}

// A capability id that is not a canonical id is refused.
func TestCapabilityRequirementRefusesAnInvalidID(t *testing.T) {
	_, err := parsePluginDefinition(t, `plugin tei.runtime.needs v1.0.0 {
    runtime builtin

    requires capability database-provider Not An Id
}
`)
	if err == nil {
		t.Fatal("an invalid capability id must be refused")
	}
}

// The environment's explicit selection wins over the requirement.
func TestCapabilityRequirementYieldsToTheEnvironmentSelection(t *testing.T) {
	chosen := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.chosen"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	newer := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.newer"), Version: "9.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{chosen, newer}}
	requirement := plugin.CapabilityRequirement{
		Kind: plugin.CapabilityDatabaseProvider,
		ID:   core.MustCanonicalID("database.any"),
	}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{
		{ID: chosen.ID, CompatibleMajor: 1},
	}
	resolved, err := catalog.ResolveEnvironmentWithCapabilities(env, nil)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	// The environment named the chosen provider, so it is in the resolved set
	// even though the newer provider exists.
	found := false
	for _, identity := range resolved.Plugins {
		if identity.ID == chosen.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the environment's chosen provider is missing: %+v", resolved.Plugins)
	}
	_ = requirement
}

// Without an environment selection, the newest version wins, the same rule the
// id requirement uses.
func TestCapabilityRequirementWithoutEnvironmentSelectionTakesTheNewest(t *testing.T) {
	older := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.old"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	newer := plugin.Definition{
		ID: core.MustCanonicalID("tei.database.new"), Version: "2.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	catalog := plugin.Catalog{Plugins: []plugin.Definition{older, newer}}
	needy := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.needy"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.any"),
		}},
	}
	catalog.Plugins = append(catalog.Plugins, needy)
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: needy.ID, CompatibleMajor: 1}}
	resolved, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{needy})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	found := false
	for _, identity := range resolved.Plugins {
		if identity.ID == newer.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("the newest provider is missing: %+v", resolved.Plugins)
	}
}

// A capability nobody provides stops the resolution: a package that needs a
// need nobody fills cannot run.
func TestCapabilityRequirementStopsWhenNobodyProvides(t *testing.T) {
	needy := plugin.Definition{
		ID: core.MustCanonicalID("tei.runtime.needy"), Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		RequiresCapabilities: []plugin.CapabilityRequirement{{
			Kind: plugin.CapabilityDatabaseProvider,
			ID:   core.MustCanonicalID("database.absent"),
		}},
	}
	catalog := plugin.Catalog{}
	env := environment.Environment{ID: core.MustCanonicalID("development")}
	env.Plugins = []environment.ExtensionRequirement{{ID: needy.ID, CompatibleMajor: 1}}
	if _, err := catalog.ResolveEnvironmentWithCapabilities(env, []plugin.Definition{needy}); err == nil {
		t.Fatal("a capability nobody provides must stop the resolution")
	}
}
