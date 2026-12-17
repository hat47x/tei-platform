package workspace_test

import (
	"path/filepath"
	"testing"

	"tei/internal/standardcomponent"
	"tei/internal/workspace"
)

func TestLoadStandardComponentCompositionWorkspace(t *testing.T) {
	root := filepath.Join("testdata", "standard-composition-workspace")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.StandardComponents) != 2 || len(loaded.StandardBindings) != 2 {
		t.Fatalf("components=%d bindings=%d", len(loaded.StandardComponents), len(loaded.StandardBindings))
	}
	var organization standardcomponent.Component
	var loginBinding standardcomponent.Binding
	for _, component := range loaded.StandardComponents {
		if component.ID == "tei.std.organization" {
			organization = component
		}
	}
	if len(organization.Requires) != 1 || organization.Requires[0].Component != "tei.std.login" || organization.Requires[0].Version != "1.0.0" {
		t.Fatalf("requires=%+v", organization.Requires)
	}
	if organization.ItemGroups[1].Data != "org.assignment" {
		t.Fatalf("assignment group data=%q", organization.ItemGroups[1].Data)
	}
	for _, binding := range loaded.StandardBindings {
		if binding.Component == "tei.std.login" {
			loginBinding = binding
		}
	}
	aliases := 0
	for _, item := range loginBinding.Items {
		if item.Of != "" {
			aliases++
		}
	}
	if aliases != 1 {
		t.Fatalf("alias items=%d in %+v", aliases, loginBinding.Items)
	}

	report, err := standardcomponent.Resolve(loaded.World, loaded.StandardComponents, loaded.StandardBindings)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("diagnostics=%+v", report.Diagnostics)
	}
	statuses := map[string]string{}
	for _, app := range report.Applications {
		statuses[string(app.Component)] = app.Status
		if app.Component == "tei.std.organization" {
			if len(app.Requires) != 1 || app.Requires[0].Status != standardcomponent.StatusResolved {
				t.Fatalf("requires report=%+v", app.Requires)
			}
		}
	}
	if statuses["tei.std.login"] != standardcomponent.StatusResolved {
		t.Fatalf("login status=%s", statuses["tei.std.login"])
	}
	if statuses["tei.std.organization"] != standardcomponent.StatusPartial {
		t.Fatalf("organization status=%s (validTo is the only optional unbound item)", statuses["tei.std.organization"])
	}
}
