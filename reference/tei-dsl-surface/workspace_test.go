package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
)

// LoadWorkspace reads a product Workspace with the product loader and keeps
// what it loaded: the namespace, the manifest selections and the rules. The
// evaluator can then decide a product rule without a second parser.
func TestLoadWorkspaceReconstructsTheProductDeclarations(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	w, err := LoadWorkspace(fixture, "cases")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if string(w.Namespace.ID) != "cases" {
		t.Fatalf("namespace = %q", w.Namespace.ID)
	}
	result, err := workspace.Load(fixture)
	if err != nil {
		t.Fatalf("product load: %v", err)
	}
	for _, sel := range result.OperatorImplementations {
		if got := w.Implementations[sel.Operator]; got != sel.Implementation {
			t.Fatalf("selection %s = %q, want %q", sel.Operator, got, sel.Implementation)
		}
	}
	if len(w.Rules) != len(w.Namespace.Validations) {
		t.Fatalf("rules = %d, validations = %d", len(w.Rules), len(w.Namespace.Validations))
	}

	rows := Rows{"cases.order_line": RowSet{Rows: []Row{
		{"cases.order_line.unit_price": {Kind: ValueNumber, Number: 500}},
		{"cases.order_line.unit_price": {Kind: ValueNumber, Number: 2000}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("cases.order_line.unit_price_in_range", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied {
		t.Fatalf("got = %+v", got)
	}
}

// A Workspace that declares an example table over an operator with no selected
// implementation cannot be checked: the Shell refuses it, which is the same
// fact the product reports as RULE_EXAMPLE_NOT_CHECKED.
func TestWorkspaceExampleWithoutSelectionIsRefused(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "example-unchecked")
	w, err := LoadWorkspace(fixture, "cases")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	if len(w.Examples) == 0 {
		t.Fatalf("no examples loaded")
	}
	_, _, err = w.CheckExamples(w.Examples)
	if err == nil || !strings.Contains(err.Error(), "E_NO_IMPLEMENTATION") {
		t.Fatalf("err = %v", err)
	}
}

// A Workspace whose examples ask only built-in rule kinds needs no
// implementation selection, and the Shell checks them without one.
func TestWorkspaceNativeKindExamplesAreChecked(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement")
	w, err := LoadWorkspace(fixture, "cases")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	checks, mismatches, err := w.CheckExamples(w.Examples)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 4 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
}

// The full path: a DSL source is projected into a product Workspace (native
// data + authoring rules + example table), the product loader reads it, and
// the Shell checks the example through LoadWorkspace.
func TestProjectedWorkspaceExamplesAreCheckedByTheShell(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"), filepath.Join("fixtures", "sales.validation.dsl"))
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project markdown: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_example_projection\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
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
	example := "<!-- tei: example of sales.order_line -->\n" +
		"| lineNumber | sales.order_line.line_number_positive |\n" +
		"| --- | --- |\n" +
		"| 1 | satisfied |\n" +
		"| -1 | not-satisfied |\n"
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+example), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}

	ws, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load projected workspace: %v", err)
	}
	if len(ws.Examples) != 1 {
		t.Fatalf("examples = %d", len(ws.Examples))
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: ws, Out: &out, Rows: Rows{}}
	code, err := sh.Execute(":check-examples")
	if err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "ok 2 checks") {
		t.Fatalf("out = %s", out.String())
	}
	if len(ws.Rules) == 0 || ws.Rules[0].Rule.Kind != semantic.ValidationPositive && ws.Rules[len(ws.Rules)-1].Rule.Kind != semantic.ValidationPositive {
		t.Fatalf("projected rules were not loaded: %+v", ws.Rules)
	}
}
