package standardcomponent_test

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/standardcomponent"
)

// TestPluginAssociationSeesABundleSelectedPlugin asserts that a plugin the
// environment selects through a bundle is reported as selected by the binding
// report.
//
// # Why this test exists
//
// internal/standardcomponent's associatePlugin rolled its own selection predicate:
// it scanned environment.Plugins for a matching id + CompatibleMajor. That
// predicate is blind to bundles, while the plugin contract's own selection
// (Catalog.definitionsSelectedBy, which ResolveEnvironmentScoped builds on)
// expands both direct requirements AND the bundles they name.
//
// The two therefore disagree about the same plugin in the same world: the plugin
// foundation reports envSelected=true, and this report said selected=false. A
// reader who trusts the binding report concludes the plugin is not wired in, and
// stops there — the exact "read the binding, not the plugin inventory" path the
// semantic-binding foundation is supposed to serve.
//
// The Expected is independent of the implementation: the environment names only a
// bundle, the bundle names the plugin, and the plugin is declared in the World.
func TestPluginAssociationSeesABundleSelectedPlugin(t *testing.T) {
	world := bundleSelectedWorld()

	report, err := standardcomponent.Resolve(world, components(), resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	login := bindingOf(t, report, "tei.std.login")
	if login.PluginAssociation.State != standardcomponent.PluginDeclared {
		t.Fatalf("plugin association=%+v, want state declared", login.PluginAssociation)
	}
	if !login.PluginAssociation.Selected {
		t.Fatalf("pluginAssociation=%+v, want selected: the environment names a bundle that names this plugin", login.PluginAssociation)
	}
	if len(login.PluginAssociation.SelectedEnvironments) != 1 ||
		login.PluginAssociation.SelectedEnvironments[0] != "development" {
		t.Fatalf("selectedEnvironments=%+v, want exactly development",
			login.PluginAssociation.SelectedEnvironments)
	}

	// The plugin must stay reported as selected through the bundle, not become
	// selected for the wrong reason: an environment that names neither the plugin
	// nor the bundle still reports not selected.
	unrelated := world
	unrelated.Environments = nil
	unrelatedReport, err := standardcomponent.Resolve(unrelated, components(), resolvedBindings())
	if err != nil {
		t.Fatal(err)
	}
	if other := bindingOf(t, unrelatedReport, "tei.std.login"); other.PluginAssociation.Selected {
		t.Fatalf("pluginAssociation=%+v, want not selected when nothing names the plugin", other.PluginAssociation)
	}
}

// bundleSelectedWorld is the binding fixture with the environment's direct plugin
// requirements replaced by one bundle requirement that names the same plugins.
func bundleSelectedWorld() ir.World {
	world := bindingWorld()
	bundled := []plugin.Requirement{}
	for _, requirement := range world.Environments[0].Plugins {
		bundled = append(bundled, plugin.Requirement{
			Plugin:          requirement.ID,
			CompatibleMajor: requirement.CompatibleMajor,
		})
	}
	world.Bundles = []plugin.Bundle{{ID: "tei.std.all", Version: "1.0.0", Plugins: bundled}}
	world.Environments = []environment.Environment{{
		ID:      "development",
		Bundles: []environment.ExtensionRequirement{{ID: "tei.std.all", CompatibleMajor: 1}},
	}}
	return world
}
