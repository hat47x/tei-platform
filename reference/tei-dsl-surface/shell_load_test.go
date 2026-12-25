package dslsurface

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// :load appends a source and lowers the combined forms again. The new rule sees
// the Data declared before it.
func TestShellLoadAddsASource(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	path := filepath.Join(t.TempDir(), "rule.dsl")
	if err := os.WriteFile(path, []byte(`rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":load " + path); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if len(sh.Workspace.Rules) != 1 {
		t.Fatalf("rules = %d", len(sh.Workspace.Rules))
	}
	sh.Rows = Rows{"sales.order_line": RowSet{Rows: []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}}, Coverage: CoverageComplete}}
	if code, err := sh.Execute(":decide sales.order_line.quantity_positive"); err != nil || code != ShellOK {
		t.Fatalf("decide code=%d err=%v", code, err)
	}
}

// A Workspace read through workspace.Load has no forms to extend.
func TestShellLoadRefusesAWorkspaceWithoutForms(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement"), "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":load somewhere.dsl"); err == nil || !strings.Contains(err.Error(), "no source forms") {
		t.Fatalf("err = %v", err)
	}
}

// Loading the same declaration twice is refused, not merged twice.
func TestShellLoadDuplicateIsRefused(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	path := filepath.Join(t.TempDir(), "same.dsl")
	if err := os.WriteFile(path, []byte(`data OrderLine
  attribute quantity std.decimal
`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if _, err := sh.Execute(":load " + path); err == nil {
		t.Fatalf("duplicate declaration was accepted")
	}
}

// Examples attached before :load stay attached.
// :load takes several sources and lowers each addition in turn.
func TestShellLoadManyAddsBothSources(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data Pair
  attribute left std.decimal
  attribute right std.decimal
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	dir := t.TempDir()
	a := filepath.Join(dir, "a.dsl")
	b := filepath.Join(dir, "b.dsl")
	if err := os.WriteFile(a, []byte("rule sales.pair.left_positive:\n  sales.pair.left is positive\n"), 0o644); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if err := os.WriteFile(b, []byte("rule sales.pair.right_positive:\n  sales.pair.right is positive\n"), 0o644); err != nil {
		t.Fatalf("write b: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":load " + a + " " + b); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if len(sh.Workspace.Rules) != 2 {
		t.Fatalf("rules = %d", len(sh.Workspace.Rules))
	}
}

func TestShellLoadKeepsExamples(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("fixtures", "examples", "order-examples.tei.md"))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown("inline", string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	path := filepath.Join(t.TempDir(), "more.dsl")
	if err := os.WriteFile(path, []byte("rule sales.order_line.quantity_positive_twice:\n  sales.order_line.quantity is positive\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	var out bytes.Buffer
	sh := &Shell{Workspace: w, Out: &out, Rows: Rows{}}
	if code, err := sh.Execute(":load " + path); err != nil || code != ShellOK {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if len(sh.Workspace.Examples) != 1 {
		t.Fatalf("examples = %d", len(sh.Workspace.Examples))
	}
}
