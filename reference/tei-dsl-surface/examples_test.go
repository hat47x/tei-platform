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

func TestReadExamplesFileRetainsTableAndExpectationOrigins(t *testing.T) {
	const path = "semantic/sales/examples.tei.md"
	source := "# examples\n\n<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.qty_positive |\n| --- | --- |\n| 3 | satisfied |\n"
	tables, err := ReadExamplesFile(path, source)
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != 1 {
		t.Fatalf("tables=%d", len(tables))
	}
	table := tables[0]
	if table.File != path || table.Line != 3 || table.Col != 1 {
		t.Fatalf("table origin=%+v", table)
	}
	mark := strings.Index(source, "<!-- tei:")
	if table.Span.Start != mark || table.Span.End != mark+len("<!-- tei: example of sales.order_line -->") {
		t.Fatalf("table span=%+v", table.Span)
	}
	if len(table.HeaderSources) != 1 || table.HeaderSources[0].File != path || table.HeaderSources[0].Line != 4 {
		t.Fatalf("header origins=%+v", table.HeaderSources)
	}
	if len(table.RowSources) != 1 || len(table.RowSources[0]) != 1 || table.RowSources[0][0].File != path || table.RowSources[0][0].Line != 6 {
		t.Fatalf("row cell origins=%+v", table.RowSources)
	}
	if len(table.Expectations) != 1 {
		t.Fatalf("expectations=%+v", table.Expectations)
	}
	expectAt := strings.Index(source, "satisfied")
	expectation := table.Expectations[0]
	if expectation.File != path || expectation.Line != 6 || expectation.Col != 7 || expectation.Span.Start != expectAt || expectation.Span.End != expectAt+len("satisfied") {
		t.Fatalf("expectation origin=%+v", expectation)
	}
}

func TestExampleRowsReportTheAuthoredHeaderAndBadCellLocation(t *testing.T) {
	const path = "semantic/sales/examples.tei.md"
	definitions := "namespace sales\ndata OrderLine\n  attribute quantity std.integer\nrule sales.order_line.quantity_positive\n  sales.order_line.quantity is positive\n"
	forms, err := Read([]byte(definitions))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := Lower(forms)
	if err != nil {
		t.Fatal(err)
	}
	header := "<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.quantity_positive |\n| --- | --- |\n"
	unknownHeader := header + "| 3 | satisfied |\n"
	tables, err := ReadExamplesFile(path, strings.Replace(unknownHeader, "quantity |", "unknown |", 1))
	if err != nil {
		t.Fatal(err)
	}
	_, diagnostics := workspace.exampleRows(tables[0])
	if len(diagnostics) != 1 || diagnostics[0].Code != "E_EXAMPLE_ITEM" || diagnostics[0].File != path || diagnostics[0].Line != 2 || diagnostics[0].Col != 3 {
		t.Fatalf("header diagnostic=%+v", diagnostics)
	}

	badCell := header + "| three | satisfied |\n"
	tables, err = ReadExamplesFile(path, badCell)
	if err != nil {
		t.Fatal(err)
	}
	_, diagnostics = workspace.exampleRows(tables[0])
	cellAt := strings.Index(badCell, "three")
	if len(diagnostics) != 1 || diagnostics[0].Code != "E_EXAMPLE_CELL" || diagnostics[0].File != path || diagnostics[0].Line != 4 || diagnostics[0].Col != 3 || diagnostics[0].Span.Start != cellAt {
		t.Fatalf("cell diagnostic=%+v", diagnostics)
	}
}

func TestReadExamplesFileReportsUnknownRuleAtItsAuthoredHeader(t *testing.T) {
	const path = "semantic/sales/examples.tei.md"
	source := "<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.unknown_rule |\n| --- | --- |\n| 3 | satisfied |\n"
	forms, err := Read([]byte("namespace sales\ndata OrderLine\n  attribute quantity std.integer\nrule sales.order_line.quantity_positive\n  sales.order_line.quantity is positive\n"))
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := Lower(forms)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := ReadExamplesFile(path, source)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = workspace.CheckExamples(tables)
	diagnostics, ok := err.(*Diagnostics)
	if !ok || len(diagnostics.Items) != 1 {
		t.Fatalf("diagnostics=%+v err=%v", diagnostics, err)
	}
	ruleAt := strings.Index(source, "sales.order_line.unknown_rule")
	got := diagnostics.Items[0]
	if got.Code != "E_EXAMPLE_RULE" || got.File != path || got.Line != 2 || got.Col != 14 || got.Span.Start != ruleAt || got.Span.End != ruleAt+len("sales.order_line.unknown_rule") || got.PositionSource != "reader" {
		t.Fatalf("rule diagnostic=%+v", got)
	}
}

func TestReadExamplesFileLocatesMarkdownReaderErrors(t *testing.T) {
	const path = "semantic/sales/bad-examples.tei.md"
	source := "# broken\n\n<!-- tei: example of sales.order_line -->\n| quantity | sales.order_line.qty_positive |\n| --- | --- |\n| 3 | invalid |\n"
	_, err := ReadExamplesFile(path, source)
	diagnostics, ok := err.(*Diagnostics)
	if !ok || len(diagnostics.Items) != 1 {
		t.Fatalf("diagnostics=%+v err=%v", diagnostics, err)
	}
	diagnostic := diagnostics.Items[0]
	badAt := strings.Index(source, "invalid")
	if diagnostic.Code != "E_EXAMPLE_TABLE" || diagnostic.File != path || diagnostic.Line != 6 || diagnostic.Col != 7 || diagnostic.Span.Start != badAt || diagnostic.Span.End != badAt+len("invalid") {
		t.Fatalf("table diagnostic=%+v", diagnostic)
	}

	_, err = ReadExamplesFile(path, "```tei\nnamespace sales\n")
	diagnostics, ok = err.(*Diagnostics)
	if !ok || len(diagnostics.Items) != 1 {
		t.Fatalf("scanner diagnostics=%+v err=%v", diagnostics, err)
	}
	if got := diagnostics.Items[0]; got.Code != "E_MARKDOWN_SCAN" || got.File != path || got.Line != 1 || got.Col != 1 || got.Message != "tei fence is not closed; the rest of the document would be read as a definition" {
		t.Fatalf("scanner diagnostic=%+v", got)
	}
}

func TestReadExamplesUsesTheProductTableParser(t *testing.T) {
	path := filepath.Join("fixtures", "examples", "order-examples.tei.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	tables, err := ReadExamplesFile(path, string(b))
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
	tables, err := ReadExamplesFile(path, string(b))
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
