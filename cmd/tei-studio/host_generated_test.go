//go:build studio_generated && server

package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/operations"
)

func TestGeneratedGoServicesRunThroughRealHost(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	h, err := newStudioHost([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	bridge := &StudioBridge{host: h}
	bridgeType := reflect.TypeOf(bridge)
	// The service surface includes the generated services, the projections
	// assets/client.mjs addresses, and three Go-facing methods (two SHO relays
	// plus read-only snapshot reinspection). SettingsProjection is the declared
	// settings structure and its value owners; SettingsDesignView is the same
	// table read as a design diagram (#7854). Both are read projections.
	// The original seven projections
	// were missing from the service (#4295), so this guard
	// names all of them instead of letting a count of five stand in for the UI's
	// expectations. The two SHO methods are Go-facing: no bootstrap calls them
	// yet, and this guard is what keeps the surface from growing silently.
	// The three RequiredCellChange methods are the Workbench save client's
	// (#4583); they refuse unless the Host was started with a write grant.
	// SettingsDesignView is the settings tables' design view: the per-table
	// owner mark and the design's initial values. It is listed here because the
	// guard below compares names one by one: leaving it out does not narrow the
	// surface, it fails the count.
	want := []string{
		"AcceptRequiredCellChange",
		"CatalogWorkspace", "CommandPalette", "ExecuteCommand", "ExecuteCommandWithPeriods",
		"ExecuteCommandWithPolicy", "ExecuteCommandWithReferenceStore", "ExecuteDerivedOperation",
		"GraphProjection",
		"InspectSubject", "InspectSubjectAtSnapshot", "ListWorkspaces", "LookupRequiredCellChange", "ObserveXead", "OpenShoDocument",
		"PlanCommand", "PlanRequiredCellChange", "ResumeShoDocument", "SettingsDesignView", "SettingsProjection",
		"StoredDerivedDigest", "ValidateWorkspace",
		"ViewApplication", "ViewApplicationScreen", "ViewOperationForm", "ViewOperationSurface",
		"ViewPackage", "ViewPattern", "ViewRecipes", "ViewRecipesWorkspace",
	}
	if bridgeType.NumMethod() != len(want) {
		t.Fatalf("unexpected Wails exports: %d", bridgeType.NumMethod())
	}
	for i, method := range want {
		if bridgeType.Method(i).Name != method {
			t.Fatalf("unexpected Wails service method %d: %s", i, bridgeType.Method(i).Name)
		}
	}
	// A generated Host must use the same read-only catalogue boundary.
	if palette := bridge.CommandPalette(); len(palette) != 0 {
		t.Fatalf("generated Host without a command catalogue invented a palette: %+v", palette)
	}
	if refs := bridge.ListWorkspaces(); !refs.OK || len(refs.Value) != 1 || refs.Value[0].ID != "workspace-1" {
		t.Fatalf("allowlist lost: %+v", refs)
	}
	catalog := bridge.CatalogWorkspace("workspace-1", "")
	wantCatalog, err := operations.CatalogWorkspace(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if !catalog.OK || !reflect.DeepEqual(catalog.Value, &wantCatalog) {
		t.Fatalf("generated catalog does not match: %+v", catalog)
	}
	validation := bridge.ValidateWorkspace("workspace-1")
	wantValidation, err := operations.ValidateWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	if !validation.OK || !reflect.DeepEqual(validation.Value, &wantValidation) {
		t.Fatalf("generated validation differs, including diagnostics: %+v", validation)
	}
	if len(validation.Value.Diagnostics) == 0 {
		t.Fatal("reference diagnostics were silently discarded")
	}
	for _, id := range []string{"", "../reference/workspace", "workspace-2", "/tmp/arbitrary", " workspace-1"} {
		if res := bridge.CatalogWorkspace(id, ""); res.OK || res.Failure == nil || res.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("generated catalog admits %q: %+v", id, res)
		}
		if res := bridge.ValidateWorkspace(id); res.OK || res.Failure == nil || res.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("generated validation admits %q: %+v", id, res)
		}
	}
	if len(wantCatalog.Entries) > 0 {
		subject := wantCatalog.Entries[0].Subject
		actual := bridge.InspectSubject("workspace-1", subject.Kind, subject.ID)
		if !actual.OK || actual.Value == nil {
			t.Fatalf("unchanged inspect failed: %+v", actual)
		}
	}
}
