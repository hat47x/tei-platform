package plugin_test

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin"
)

// TestAdoptionSeesABundleSelectedPlugin asserts that the adoption decision reads
// selection from the contract's own expansion, so a plugin the environment names
// only through a bundle is reported as selected and not blocked.
//
// # Why this test exists
//
// environmentSelection in adoption.go scanned environment.Plugins directly for
// the id. That is the same bundle-blind predicate that was removed from the
// semantic-binding foundation and from the lock path, re-appearing in a third
// place: a workspace that names the plugin only through a bundle got
// selected=false from the adoption decision, and therefore an
// ADOPTION_ENVIRONMENT_DOES_NOT_SELECT blocker even though the environment does
// select it.
//
// The Expected is independent of the implementation: the environment names one
// bundle, the bundle names the plugin, and the package's version is compatible
// with the bundle's major. The decision is read from the exported
// CheckPackageAdoption so the test exercises the shipped path, not a helper.
func TestAdoptionSeesABundleSelectedPlugin(t *testing.T) {
	verification, source := adoptionFixture(t)

	env := environment.Environment{
		ID: "development",
		Bundles: []environment.ExtensionRequirement{
			{ID: "tei.std.all", CompatibleMajor: 1},
		},
	}
	// The catalog deliberately does NOT declare this identity: the adoption check
	// returns ADOPTION_PACKAGE_ALREADY_DECLARED before it reads selection when the
	// catalog already carries it, so a bundle that names a not-yet-cataloged plugin
	// is the only path that reaches environmentSelection. That is the state a
	// caller is actually in when asking "would adding this package work here".
	catalog := plugin.Catalog{
		Bundles: []plugin.Bundle{{
			ID:      "tei.std.all",
			Version: "1.0.0",
			Plugins: []plugin.Requirement{{Plugin: source.ID, CompatibleMajor: 1}},
		}},
	}

	decision := plugin.CheckPackageAdoption(verification, catalog, env)
	if !decision.Selection.Selected {
		t.Fatalf("selection=%+v, want selected: the environment names a bundle that names this plugin",
			decision.Selection)
	}
	if decision.Selection.RequiredMajor != 1 || !decision.Selection.MajorCompatible {
		t.Fatalf("selection=%+v, want the bundle's declared major honored", decision.Selection)
	}
	if hasAdoptionBlocker(decision, plugin.AdoptionEnvironmentNotSelecting) {
		t.Fatalf("blockers=%+v, want no environment-not-selecting blocker for a bundle-selected plugin",
			adoptionBlockerCodes(decision))
	}

	// An environment that names neither the plugin nor any bundle keeps it
	// unselected, so the fix does not make everything selected.
	bare := plugin.CheckPackageAdoption(verification, catalog, environment.Environment{ID: "staging"})
	if bare.Selection.Selected {
		t.Fatalf("selection=%+v, want not selected when nothing names the plugin", bare.Selection)
	}
}
