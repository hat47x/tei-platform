package plugin_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// TestSelectionExpansionLivesInOnePlace guards the "no second resolver" rule
// from the consumer side.
//
// The rule was violated three times in this cycle: the semantic-binding
// foundation, the adoption decision and (originally) the lock path each carried
// a private predicate scanning environment.Plugins. A private predicate is
// bundle-blind, so it answers "not selected" for a plugin the environment does
// select through a bundle, and the two foundations then disagree about the same
// world.
//
// This test does not enumerate call sites (that is a grep, not a test). What it
// pins is the property every caller depends on: SelectedRequirements and
// DefinitionsSelectedBy must agree on which plugin ids an environment selects,
// for direct requirements AND bundle requirements alike. If a future change
// makes one of them bundle-blind again, the disagreement shows up here.
func TestSelectionExpansionLivesInOnePlace(t *testing.T) {
	env := environment.Environment{
		ID: "development",
		// No direct plugin requirement at all: the environment names only bundles.
		Bundles: []environment.ExtensionRequirement{
			{ID: "tei.std.all", CompatibleMajor: 1},
		},
	}
	catalog := plugin.Catalog{
		Plugins: []plugin.Definition{
			{ID: "tei.bundled", Version: "1.0.0"},
			{ID: "tei.unrelated", Version: "1.0.0"},
		},
		Bundles: []plugin.Bundle{{
			ID:      "tei.std.all",
			Version: "1.0.0",
			Plugins: []plugin.Requirement{{Plugin: "tei.bundled", CompatibleMajor: 1}},
		}},
	}

	requirements := map[plugin.Identity]int{}
	for _, req := range catalog.SelectedRequirements(env) {
		requirements[plugin.Identity{ID: req.Plugin, Version: "1.0.0"}] = req.CompatibleMajor
	}
	definitions := map[string]bool{}
	for _, d := range catalog.DefinitionsSelectedBy(env) {
		definitions[string(d.ID)] = true
	}

	// The bundled plugin must appear in BOTH answers. A bundle-blind predicate
	// drops it from both, and that is exactly the bug this guards.
	for _, id := range []string{"tei.bundled", "tei.unrelated"} {
		key := plugin.Identity{ID: pluginCanonicalMust(t, id), Version: "1.0.0"}
		_, inRequirements := requirements[key]
		if inRequirements != definitions[id] {
			t.Errorf("plugin %s: requirements=%v definitions=%v; the two rules disagree", id, inRequirements, definitions[id])
		}
	}

	// The bundled plugin is selected even though no direct requirement names it.
	if _, ok := requirements[plugin.Identity{ID: pluginCanonicalMust(t, "tei.bundled"), Version: "1.0.0"}]; !ok {
		t.Fatalf("requirements=%+v, want tei.bundled selected through the bundle", requirements)
	}
	// An unrelated plugin is not selected.
	if _, ok := requirements[plugin.Identity{ID: pluginCanonicalMust(t, "tei.unrelated"), Version: "1.0.0"}]; ok {
		t.Fatalf("requirements=%+v, want tei.unrelated NOT selected", requirements)
	}
	// The bundle's declared major is carried, not defaulted.
	if got := requirements[plugin.Identity{ID: pluginCanonicalMust(t, "tei.bundled"), Version: "1.0.0"}]; got != 1 {
		t.Fatalf("bundled requirement major=%d, want the bundle's declared 1", got)
	}

	// An environment that names nothing selects nothing, so the expansion cannot
	// become "everything is selected".
	empty := plugin.Catalog{}
	if reqs := empty.SelectedRequirements(environment.Environment{ID: "staging"}); len(reqs) != 0 {
		t.Fatalf("SelectedRequirements for an empty environment = %+v, want none", reqs)
	}
}

// pluginCanonicalMust parses a canonical id or fails the test.
func pluginCanonicalMust(t *testing.T, id string) core.CanonicalID {
	t.Helper()
	parsed, err := core.ParseCanonicalID(id)
	if err != nil {
		t.Fatalf("bad canonical id %q: %v", id, err)
	}
	return parsed
}
