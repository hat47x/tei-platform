//go:build server

package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/operations"
	"tei/internal/sourceindex"
)

func TestNormalStudioBridgeUsesHostSelectedLocalInspector(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	host, err := newStudioHost([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	bridge := &StudioBridge{host: host}
	// The exported surface is a tripwire: it is what the Wails service publishes.
	// It was 5 while assets/client.mjs already addressed 12 names, so every
	// Workbench view and command action called a method that was never
	// registered (#4295). The seven projections the client names are now
	// registered, and TestStudioBridgeRegistersEveryClientMethod keeps the two
	// sides in step instead of leaving it to this count alone.
	//
	// The two SHO relay methods are counted here too: they are Go-facing, so
	// assets/client.mjs does not name them, and this count is what keeps the
	// surface from growing without anyone saying so. The derived operation
	// surface, form, and application screen are read projections over the
	// same World the CLI reads (#1127). The screen has no panel consumer yet.
	// SettingsDesignView is the settings tables' design view: the owner marks and
	// the initial values, read through the same World.
	// SettingsProjection is the fourth read projection (#4583): the declared
	// settings structure and its value owners, read through the same World.
	// ExecuteDerivedOperation is the first WRITE entrance: it runs a derived
	// operation through the host-composed execution service.
	// Required-cell changes use the separate Workbench save client (#4583).
	// ViewRecipesWorkspace is the standard-recipe reading of the whole Workspace:
	// the CLI's reading when no application is named, so a screen can show that
	// one declaration clears entries in more than one application.
	// CommandPalette is the catalogue-derived read projection used by the
	// bootstrap through Call.ByName. It adds one reviewed service method.
	typ := reflect.TypeOf(bridge)
	if typ.NumMethod() != 30 {
		t.Fatalf("Studio Bridge exported surface changed: %d methods", typ.NumMethod())
	}
	if _, ok := typ.MethodByName("CommandPalette"); !ok {
		t.Fatal("Studio Bridge lost the command palette projection")
	}
	if palette := bridge.CommandPalette(); len(palette) != 0 {
		t.Fatalf("Host without a command catalogue invented a palette: %+v", palette)
	}
	got := bridge.InspectSubject("workspace-1", "semantic-data", "sales.order")
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	trustedRoot, err := filepath.EvalSymlinks(absoluteRoot)
	if err != nil {
		t.Fatal(err)
	}
	want, err := operations.InspectSubject(trustedRoot, sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Value == nil || got.Failure != nil ||
		got.Value.Subject.Kind != "semantic-data" ||
		got.Value.Subject.ID != "sales.order" ||
		!reflect.DeepEqual(*got.Value, want) {
		t.Fatalf("Studio selected Inspector read failed: %+v", got)
	}
	current := bridge.InspectSubjectAtSnapshot("workspace-1", "semantic-data",
		"sales.order", got.Value.SnapshotFingerprint)
	if !current.OK || current.Value == nil ||
		current.Value.SnapshotFingerprint != got.Value.SnapshotFingerprint {
		t.Fatalf("Wails bridge rejected current Host-selected snapshot: %+v", current)
	}
}

func TestStudioSelectedInspectorStillEnforcesWorkspaceAllowlist(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	host, err := newStudioHost([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	bridge := &StudioBridge{host: host}
	for _, id := range []string{"workspace-2", "", "../workspace", "workspace-1/../"} {
		r := bridge.InspectSubject(id, "semantic-data", "sales.order")
		if r.OK || r.Failure == nil || r.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("Studio selected Inspector accepted workspace %q: %+v", id, r)
		}
	}
}
