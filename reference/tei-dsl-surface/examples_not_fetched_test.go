package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The word `not-fetched` states that nobody read the cell, whatever the item's
// type (section 8.3). The rule is then undecided: the word is never a text, a
// day or a refused number. The quoted text is a value the record holds. The
// answers are the same for a file, and for the Workspace it is projected to.
func TestExampleNotFetchedCellIsUnread(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
data OrderLine
  attribute note std.text
  attribute active std.boolean
  attribute starts std.date
  attribute ends std.date
  attribute quantity std.integer
operator sales.note_non_empty
  takes value: text
operator sales.is_active
  takes value: truth
implement sales.note_non_empty use tei.text.non-empty
implement sales.is_active use tei.truth.is-true
rule sales.order_line.note_stated:
  sales.order_line.note is sales.note_non_empty
rule sales.order_line.is_active:
  sales.order_line.active is sales.is_active
rule sales.order_line.period_in_order:
  sales.order_line.starts is not after sales.order_line.ends
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	const authored = `<!-- tei: example of sales.order_line -->
| note | active | starts | ends | quantity | sales.order_line.note_stated | sales.order_line.is_active | sales.order_line.period_in_order | sales.order_line.quantity_positive |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| "A" | true | 2026-04-01 | 2026-04-30 | 3 | satisfied | satisfied | satisfied | satisfied |
| not-fetched | not-fetched | not-fetched | 2026-04-30 | not-fetched | undecided | undecided | undecided | undecided |
| "not-fetched" | false | 2026-04-01 | not-fetched | 0 | satisfied | not-satisfied | undecided | not-satisfied |
`
	tables, err := ReadExamples(authored)
	if err != nil {
		t.Fatalf("examples: %v", err)
	}
	check := func(name string, w *Workspace, tables []ExampleTable) {
		t.Helper()
		checks, mismatches, err := w.CheckExamples(tables)
		if err != nil || checks != 12 || len(mismatches) != 0 {
			t.Errorf("%s: checks=%d mismatches=%+v err=%v, want 12 agreements", name, checks, mismatches, err)
		}
	}
	check("file", w, tables)

	projected, err := ProjectExamples(w, tables)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	if strings.TrimSpace(projected) != strings.TrimSpace(authored) {
		t.Fatalf("the projection changed the table:\n%s", projected)
	}
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	rules, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project rules: %v", err)
	}
	root := t.TempDir()
	for name, text := range map[string]string{
		"tei.workspace.yaml": "workspace: not_fetched\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n" +
			"  - operator: sales.note_non_empty\n    use: tei.text.non-empty\n  - operator: sales.is_active\n    use: tei.truth.is-true\n",
		"semantic/sales/definitions.tei": native,
		"semantic/sales/rules.tei.md":    "# rules\n\n```tei\n" + rules + "```\n\n" + projected,
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := LoadWorkspace(root, "sales")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	check("workspace", loaded, loaded.Examples)
	again, err := ProjectExamples(loaded, loaded.Examples)
	if err != nil || strings.TrimSpace(again) != strings.TrimSpace(authored) {
		t.Fatalf("the Workspace's table was not written back as authored: %v\n%s", err, again)
	}
}
