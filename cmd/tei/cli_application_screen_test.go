package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
)

func TestApplicationScreenCLIRejectsInvalidApplicationBeforeWorkspaceRead(t *testing.T) {
	// A malformed ID is a user input error, not a reason to panic or load a
	// possibly unavailable Workspace. No output file must be produced.
	out := filepath.Join(t.TempDir(), "screen.json")
	err := runApplicationScreenCommand(
		filepath.Join(t.TempDir(), "workspace-does-not-exist"),
		"Roster.Invalid-Id", "json", out, "",
	)
	if err == nil || !strings.Contains(err.Error(), "invalid canonical id") {
		t.Fatalf("invalid application must be rejected before Workspace read: %v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("rejected request created an output artifact: %v", statErr)
	}
}

func TestApplicationScreenCLIDerivesOnlyReadOnlyFormsAndPlacedNavigation(t *testing.T) {
	path := filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace")
	out := filepath.Join(t.TempDir(), "screen.json")
	if err := runApplicationScreenCommand(path, "roster", "json", out, ""); err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var screen operations.ApplicationScreen
	if err := json.Unmarshal(encoded, &screen); err != nil {
		t.Fatalf("decode application-screen JSON: %v", err)
	}
	if screen.SchemaVersion != operations.ApplicationScreenSchemaVersion ||
		screen.Effect != "read-only" || screen.Application != "roster" {
		t.Fatalf("unexpected screen identity/authority: %+v", screen)
	}
	if len(screen.Screens) == 0 {
		t.Fatal("the declared application produced no screen")
	}
	placed := make(map[string]bool)
	for _, dataScreen := range screen.Screens {
		for _, operation := range dataScreen.Operations {
			if operation.Form.Operation != operation.ID ||
				operation.Form.Target != string(dataScreen.Target) ||
				operation.Form.Kind != operation.Kind ||
				operation.Form.Effect != "read-only" {
				t.Fatalf("placed operation does not match its read-only form: %+v", operation)
			}
			if placed[operation.ID] {
				t.Fatalf("one operation was placed twice: %q", operation.ID)
			}
			placed[operation.ID] = true
		}
	}
	for _, transition := range screen.Navigation {
		if !placed[transition.From] || !placed[transition.To] {
			t.Fatalf("navigation references an operation without a form: %+v", transition)
		}
	}
	for _, gap := range screen.Unplaced {
		if placed[gap.Operation] {
			t.Fatalf("unplaced operation was also placed: %+v", gap)
		}
	}
}

func TestApplicationScreenCLIRejectsUnknownApplicationWithoutWritingAnArtifact(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace")
	out := filepath.Join(t.TempDir(), "screen.json")
	err := runApplicationScreenCommand(workspace, "unknown_app", "json", out, "")
	if err == nil || !strings.Contains(err.Error(), "not declared") {
		t.Fatalf("unknown application should fail explicitly: %v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("unknown application wrote a screen: %v", statErr)
	}
}
