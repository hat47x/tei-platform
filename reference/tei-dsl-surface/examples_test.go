package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lowerMarkdownFile(t *testing.T, path string) (*Workspace, string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	w, err := LowerMarkdown(path, string(b))
	if err != nil {
		t.Fatalf("lower %s: %v", path, err)
	}
	return w, string(b)
}

func TestReadExamplesUsesTheProductTableParser(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples.tei.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	tables, err := ReadExamples(string(b))
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	if len(tables) != 1 {
		t.Fatalf("tables = %d", len(tables))
	}
	tb := tables[0]
	if tb.Data != "sales.order_line" {
		t.Fatalf("data = %q", tb.Data)
	}
	if len(tb.Headers) != 2 || tb.Headers[0] != "lineNumber" || tb.Headers[1] != "quantity" {
		t.Fatalf("headers = %v", tb.Headers)
	}
	if len(tb.Rows) != 3 {
		t.Fatalf("rows = %d", len(tb.Rows))
	}
	if len(tb.Expectations) != 3 {
		t.Fatalf("expectations = %d", len(tb.Expectations))
	}
	for _, e := range tb.Expectations {
		if e.Rule != "sales.order_line.quantity_positive" || e.Row < 0 {
			t.Fatalf("expectation = %+v", e)
		}
	}
}

func TestExampleTablesOfTheProductFixtureAreRead(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement", "semantic", "cases", "examples.tei.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	tables, err := ReadExamples(string(b))
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	if len(tables) != 2 {
		t.Fatalf("tables = %d", len(tables))
	}
	for _, tb := range tables {
		if tb.Data != "cases.order_line" || len(tb.Rows) != 2 || len(tb.Expectations) != 2 {
			t.Fatalf("table = %+v", tb)
		}
	}
}

// The example table is data. The expected answers are the author's, and the
// typed evaluator reproduces all three, including the empty cell as absence.
func TestExamplesMatchTheTypedEvaluator(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples.tei.md")
	w, src := lowerMarkdownFile(t, path)
	tables, err := ReadExamples(src)
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	checks, mismatches, err := w.CheckExamples(tables)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 3 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
}

func TestExamplesReportAMismatch(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples-wrong.tei.md")
	w, src := lowerMarkdownFile(t, path)
	tables, err := ReadExamples(src)
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	checks, mismatches, err := w.CheckExamples(tables)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 1 || len(mismatches) != 1 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
	m := mismatches[0]
	if m.Rule != "sales.order_line.quantity_positive" || m.Row != 1 || m.Expected != "not-satisfied" || m.Got != "satisfied" {
		t.Fatalf("mismatch = %+v", m)
	}
}

func TestExamplesAllRowsExpectation(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples-allrows.tei.md")
	w, src := lowerMarkdownFile(t, path)
	tables, err := ReadExamples(src)
	if err != nil {
		t.Fatalf("read examples: %v", err)
	}
	if len(tables[0].Expectations) != 1 || tables[0].Expectations[0].Row != -1 {
		t.Fatalf("expectation = %+v", tables[0].Expectations)
	}
	checks, mismatches, err := w.CheckExamples(tables)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 1 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
}

func TestExampleCellTypeFollowsTheDeclaration(t *testing.T) {
	src := "# text column\n\n```tei\nnamespace sales\ndata OrderLine\n  attribute code std.text\nrule sales.order_line.code_positive\n  sales.order_line.code is positive\n```\n\n<!-- tei: example of sales.order_line -->\n| code | sales.order_line.code_positive |\n| --- | --- |\n| 001 | satisfied |\n"
	forms, err := ReadMarkdown("# text column\n\n```tei\nnamespace sales\ndata OrderLine\n  attribute code std.text\n```\n")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	tables, err := ReadExamples(src)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	rows, diags := w.exampleRows(tables[0])
	if len(diags) > 0 {
		t.Fatalf("rows: %v", (&Diagnostics{Items: diags}).Error())
	}
	if rows[0]["sales.order_line.code"].Kind != ValueText || rows[0]["sales.order_line.code"].Text != "001" {
		t.Fatalf("cell = %+v", rows[0]["sales.order_line.code"])
	}
}

func TestExamplesRefuseUndeclaredData(t *testing.T) {
	src := "# wrong data\n\n<!-- tei: example of sales.other -->\n| a | sales.order_line.quantity_positive |\n| --- | --- |\n| 1 | satisfied |\n"
	_, err := ReadExamples(src)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	forms, _ := ReadMarkdown("# wrong data\n\n```tei\nnamespace sales\ndata OrderLine\n  attribute quantity std.integer\nrule sales.order_line.quantity_positive\n  sales.order_line.quantity is positive\n```\n")
	w, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	tables, _ := ReadExamples(src)
	_, _, err = w.CheckExamples(tables)
	if err == nil || !strings.Contains(err.Error(), "E_EXAMPLE_DATA") {
		t.Fatalf("err = %v", err)
	}
}
