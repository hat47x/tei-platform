package dslsurface

import (
	"os"
	"path/filepath"
	"sort"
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

// A loaded Workspace's examples keep both their rows and their example role
// when they are projected and read back by the product Loader.
func TestProjectedExamplesKeepTheExampleRole(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "example-agreement")
	w1, err := LoadWorkspace(fixture, "cases")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	examples, err := ProjectExamples(w1, w1.Examples)
	if err != nil {
		t.Fatalf("project examples: %v", err)
	}
	native, err := ProjectNativeTEI(w1)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w1)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_example_role\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "cases")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+examples), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	w2, err := LoadWorkspace(temp, "cases")
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if checks, mismatches, err := w2.CheckExamples(w2.Examples); err != nil || checks != 4 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v err=%v", checks, mismatches, err)
	}
	a := exampleRoleKeys(w1)
	b := exampleRoleKeys(w2)
	if a != b {
		t.Fatalf("example role changed:\n before: %s\n after:  %s", a, b)
	}
	if a == "" {
		t.Fatalf("no example role before projection")
	}
}

func exampleRoleKeys(w *Workspace) string {
	var lines []string
	for _, binding := range w.Roles {
		if binding.Role != RoleExample {
			continue
		}
		keys := append([]string(nil), binding.Keys...)
		sort.Strings(keys)
		lines = append(lines, binding.Subject+" "+strings.Join(keys, ","))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// An all-rows expectation is expressible when the rule's operator reads every
// row: the projection writes it back and the product loader accepts it. The
// check itself is refused because the product loader does not carry `per` into
// semantic.Validation yet, so LoadWorkspace cannot reconstruct the scope. That
// is the known D3 gap, not a projection failure.
func TestProjectExamplesAllRowsForARowScopedRule(t *testing.T) {
	source := `namespace sales
data OrderLine
  attribute quantity std.integer
data Order
  attribute orderId std.identifier
  relation lines to sales.order_line many
operator sales.every_at_most
  takes value: number of each row
  takes limit: number
  refutes on some rows
implement sales.every_at_most use tei.number.every-at-most
rule sales.order_line.quantities_bounded:
  sales.order_line.quantity is sales.every_at_most limit: 10 per sales.order.lines
`
	w, err := lowerSource(t, source)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	example := "<!-- tei: example of sales.order_line expecting sales.order_line.quantities_bounded satisfied -->\n" +
		"| quantity |\n| --- |\n| 3 |\n| 7 |\n"
	tables, err := ReadExamples(example)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	projected, err := ProjectExamples(w, tables)
	if err != nil {
		t.Fatalf("project examples: %v", err)
	}

	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_allrows\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: sales.every_at_most\n    use: tei.number.every-at-most\n"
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
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+projected), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Examples) != 1 || !strings.Contains(projected, "expecting sales.order_line.quantities_bounded satisfied") {
		t.Fatalf("projection = %s", projected)
	}
	// D3 boundary: the product does not transport the per scope, and
	// LoadWorkspace does not invent one from the attribute prefix. The
	// reconstructed rule keeps an empty ScopeRelation until the product
	// transports it (decision D3-A). When that changes, this assertion flags it.
	for _, rd := range loaded.Rules {
		if rd.OperatorID != "" && rd.ScopeRelation != "" {
			t.Fatalf("LoadWorkspace invented scope %q for %s without the D3 transport", rd.ScopeRelation, rd.Rule.ID)
		}
	}
	_, _, err = loaded.CheckExamples(loaded.Examples)
	if err == nil || !strings.Contains(err.Error(), "E_RULE_SCOPE") {
		t.Fatalf("err = %v (want the documented scope transport gap)", err)
	}
}

// Cells are written in the type the Data declares: text quoted, truth as a
// word, date as YYYY-MM-DD, number as an authored decimal, an absent cell empty.
func TestProjectExamplesFormatsTypedCells(t *testing.T) {
	source := `namespace sales
data OrderLine
  attribute code std.text
  attribute active std.boolean
  attribute plannedOn std.date
  attribute quantity std.integer
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`
	w, err := lowerSource(t, source)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	example := "<!-- tei: example of sales.order_line -->\n" +
		"| code | active | plannedOn | quantity | sales.order_line.quantity_positive |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| \"A-1\" | true | 2026-12-13 | 3 | satisfied |\n" +
		"|  | false | 2026-12-14 | 0 | not-satisfied |\n"
	tables, err := ReadExamples(example)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	projected, err := ProjectExamples(w, tables)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(projected, `| "A-1" | true | 2026-12-13 | 3 | satisfied |`) {
		t.Fatalf("first row not formatted as declared types:\n%s", projected)
	}
	if !strings.Contains(projected, `|  | false | 2026-12-14 | 0 | not-satisfied |`) {
		t.Fatalf("absent text cell is not empty:\n%s", projected)
	}

	// The product reader must read the projected table back, and the two
	// expectations must still hold through the Shell.
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_cells\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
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
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+projected), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	checks, mismatches, err := loaded.CheckExamples(loaded.Examples)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 2 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
	}
}

// An empty text and an absent cell are different facts: `""` is a text the
// record holds, an empty cell states no value. The projection keeps them apart
// and the product loader reads the same distinction.
func TestProjectExamplesKeepEmptyTextAndAbsentApart(t *testing.T) {
	source := `namespace sales
data Pair
  attribute note std.text
operator sales.note_non_empty
  takes value: text
implement sales.note_non_empty use tei.text.non-empty
rule sales.pair.note_non_empty:
  sales.pair.note is sales.note_non_empty
`
	w, err := lowerSource(t, source)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	example := "<!-- tei: example of sales.pair -->\n" +
		"| note | sales.pair.note_non_empty |\n" +
		"| --- | --- |\n" +
		"| \"\" | not-satisfied |\n" +
		"|  | undecided |\n"
	tables, err := ReadExamples(example)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	projected, err := ProjectExamples(w, tables)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if !strings.Contains(projected, `| "" | not-satisfied |`) {
		t.Fatalf("empty text was not written as \"\":\n%s", projected)
	}

	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_empty_text\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: sales.note_non_empty\n    use: tei.text.non-empty\n"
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
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+projected), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	checks, mismatches, err := loaded.CheckExamples(loaded.Examples)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if checks != 2 || len(mismatches) != 0 {
		t.Fatalf("checks=%d mismatches=%+v", checks, mismatches)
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
