package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectedExampleWorkspace(t *testing.T, source string) (*Workspace, *Workspace) {
	t.Helper()
	w, tables := lowerExampleFixture(t, source)
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}
	examples, err := ProjectExamples(w, tables)
	if err != nil {
		t.Fatalf("project examples: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_examples\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+examples), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load projected workspace: %v", err)
	}
	return w, loaded
}

func lowerExampleFixture(t *testing.T, source string) (*Workspace, []ExampleTable) {
	t.Helper()
	b, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(source, string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	tables, err := ReadExamples(string(b))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	return w, tables
}

// Examples are written back as the product's example tables, and the product
// loader reads them. The three row checks are carried through the write path.
func TestProjectedExamplesAreCheckedByTheProductLoader(t *testing.T) {
	_, loaded := projectedExampleWorkspace(t, filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	if len(loaded.Examples) == 0 {
		t.Fatalf("projected workspace has no examples")
	}
	checks, mismatches, err := loaded.CheckExamples(loaded.Examples)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 3 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v, want 3", checks, mismatches)
	}
}

// An all-rows expectation belongs to an operator that reads every row. A
// one-record rule cannot carry it, so the projection refuses instead of writing
// a mark the product reader rejects.
func TestProjectExamplesRefuseAnAllRowsExpectationForAOneRecordRule(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("fixtures", "examples", "order-examples-allrows.tei.md"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown("inline", string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	tables, err := ReadExamples(string(b))
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	_, err = ProjectExamples(w, tables)
	if err == nil || !strings.Contains(err.Error(), "E_PROJECT_EXAMPLE_EXPECTING") {
		t.Fatalf("err = %v", err)
	}
}

func TestProjectedExampleMismatchIsFoundByTheProductLoader(t *testing.T) {
	_, loaded := projectedExampleWorkspace(t, filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md"))
	checks, mismatches, err := loaded.CheckExamples(loaded.Examples)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 1 || len(mismatches) != 1 || mismatches[0].Got != StateSatisfied {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
}

func TestProjectExamplesRefusesUnknownData(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	tables := []ExampleTable{{Data: "sales.unknown", Headers: []string{"quantity"}}}
	_, err := ProjectExamples(w, tables)
	if err == nil || !strings.Contains(err.Error(), "E_PROJECT_EXAMPLE_DATA") {
		t.Fatalf("err = %v", err)
	}
}
