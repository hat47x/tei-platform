package main

import (
	"path/filepath"
	"testing"

	"tei/internal/workspace"
)

// exampleWorkspace is the directory the selection tests read.
func exampleWorkspace() string { return filepath.Join(exampleRoot) }

// loadExampleWorld returns the plugin IDs the example workspace declares.
func loadExampleWorld() ([]string, error) {
	loaded, err := workspace.Load(exampleWorkspace())
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(loaded.World.Plugins))
	for _, definition := range loaded.World.Plugins {
		ids = append(ids, string(definition.ID))
	}
	return ids, nil
}

func TestLoadSelectionReadsTheDeclaredGroup(t *testing.T) {
	selection, err := LoadSelection(exampleWorkspace(), "development")
	if err != nil {
		t.Fatalf("load the example selection: %v", err)
	}
	if selection.Environment != "development" || len(selection.Plugins) != 3 {
		t.Fatalf("selection: %#v", selection)
	}
	for _, want := range []string{pluginTargets, pluginGenerators, pluginImporters} {
		if !selection.Selected(want) {
			t.Fatalf("development does not select %s: %v", want, selection.Plugins)
		}
	}
	for _, group := range []string{groupTargets, groupGenerators, groupImporters} {
		if err := selection.RequireGroup(group); err != nil {
			t.Fatalf("development should allow %s: %v", group, err)
		}
	}
}

func TestSelectionWithoutGroupRefusesEveryGroup(t *testing.T) {
	selection, err := LoadSelection(exampleWorkspace(), "minimal")
	if err != nil {
		t.Fatalf("load the minimal selection: %v", err)
	}
	if len(selection.Plugins) != 0 {
		t.Fatalf("minimal selects plugins: %#v", selection)
	}
	for _, group := range []string{groupTargets, groupGenerators, groupImporters} {
		err := selection.RequireGroup(group)
		refusal, ok := err.(*Refusal)
		if !ok || refusal.Code != "SELECTION_GROUP_NOT_SELECTED" {
			t.Fatalf("%s: refusal = %#v", group, err)
		}
	}
}

func TestLoadSelectionRefusesUnknownEnvironmentAndWorkspace(t *testing.T) {
	if _, err := LoadSelection(exampleWorkspace(), "production"); err == nil {
		t.Fatal("an environment the example does not declare was accepted")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "SELECTION_ENVIRONMENT_UNKNOWN" {
		t.Fatalf("refusal = %#v", err)
	}
	if _, err := LoadSelection(filepath.Join(exampleRoot, "no-such-workspace"), "development"); err == nil {
		t.Fatal("a missing workspace was accepted")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "SELECTION_WORKSPACE_UNREADABLE" {
		t.Fatalf("refusal = %#v", err)
	}
}

// The plugin identifiers the tool requires are the identifiers the example
// declares. A rename on either side makes this test fail rather than making
// every selection silently empty.
func TestGroupPluginIdentifiersMatchTheExampleDeclarations(t *testing.T) {
	loaded, err := loadExampleWorld()
	if err != nil {
		t.Fatalf("load the example world: %v", err)
	}
	declared := map[string]bool{}
	for _, definition := range loaded {
		declared[string(definition)] = true
	}
	for _, pluginID := range []string{pluginTargets, pluginGenerators, pluginImporters} {
		if !declared[pluginID] {
			t.Fatalf("the selection table names %s, which the example workspace does not declare", pluginID)
		}
	}
}

func TestStandaloneCommandsNeedNoSelection(t *testing.T) {
	if selection, err := selectionFor("", "", groupTargets); err != nil || selection != nil {
		t.Fatalf("standalone selection = %#v, %v", selection, err)
	}
	if _, err := selectionFor(exampleWorkspace(), "", groupTargets); err == nil {
		t.Fatal("half a selection was accepted")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "SELECTION_INCOMPLETE" {
		t.Fatalf("refusal = %#v", err)
	}
}

// The CLI path that uses the selection is exercised end to end: a generation
// against the selected environment succeeds, and the same generation against
// the minimal environment is refused before a file is written.
func TestGenerateUsesTheEnvironmentSelection(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	planPath := filepath.Join(t.TempDir(), "plan.json")
	rawPlan, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeText(planPath, string(rawPlan)); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	envelope := runGenerate([]string{
		"-plan", planPath, "-target", "aws", "-generator", "terraform", "-out", outDir,
		"-workspace", exampleWorkspace(), "-environment", "development",
	})
	if !envelope.OK {
		t.Fatalf("selected generation was refused: %#v", envelope.Error)
	}
	envelope = runGenerate([]string{
		"-plan", planPath, "-target", "aws", "-generator", "terraform", "-out", t.TempDir(),
		"-workspace", exampleWorkspace(), "-environment", "minimal",
	})
	if envelope.OK {
		t.Fatal("a generation against the minimal environment was accepted")
	}
	refusal, ok := envelope.Error.(*Refusal)
	if !ok || refusal.Code != "SELECTION_GROUP_NOT_SELECTED" {
		t.Fatalf("refusal = %#v", envelope.Error)
	}
}
