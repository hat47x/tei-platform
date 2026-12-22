package dslsurface

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// The same source can be expressed in the two placements the objective names:
// one Markdown home page (definitions, rules and examples together) and the
// product's split layout (`definitions.tei` + `rules.tei.md`). The reference
// projects the single page into the split layout and reads it back through the
// product loader; both placements decide the same rule on the same rows.
func TestBothPlacementsDecideTheSameRule(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "integration.tei.md"))

	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.qty": {Kind: ValueNumber, Number: 3}, "demo.item.cap": {Kind: ValueNumber, Number: 8}},
		{"demo.item.qty": {Kind: ValueNumber, Number: 5}, "demo.item.cap": {Kind: ValueNumber, Number: 8}},
	}, Coverage: CoverageComplete}}
	single, err := w.Decide("demo.item.qty_at_most", rows)
	if err != nil {
		t.Fatalf("decide single page: %v", err)
	}

	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project authoring: %v", err)
	}
	examples, err := ProjectExamples(w, w.Examples)
	if err != nil {
		t.Fatalf("project examples: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_placement\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.at_most\n    use: tei.number.at-most\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+examples), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}

	loaded, err := LoadWorkspace(temp, "demo")
	if err != nil {
		t.Fatalf("load split placement: %v", err)
	}
	split, err := loaded.Decide("demo.item.qty_at_most", rows)
	if err != nil {
		t.Fatalf("decide split placement: %v", err)
	}
	if split.State != single.State {
		t.Fatalf("placements disagree: single=%+v split=%+v", single, split)
	}
	// Rules keep their kind/subject/operator identity across placements; the
	// scope is the known product gap (D3), so it is compared deliberately.
	if len(loaded.Rules) != 1 || string(loaded.Rules[0].Rule.ID) != "demo.item.qty_at_most" {
		t.Fatalf("loaded rules = %+v", loaded.Rules)
	}
	if string(loaded.Rules[0].OperatorID) != "demo.at_most" {
		t.Fatalf("loaded operator = %q", loaded.Rules[0].OperatorID)
	}

	// The macro-made Data and the value-carrying type travel across placements.
	if !strings.Contains(string(native), "data Extra") {
		t.Fatalf("projection does not carry the macro-made Data:\\n%s", native)
	}
	if !hasData(w.Namespace, "demo.extra") || !hasData(loaded.Namespace, "demo.extra") {
		t.Fatalf("macro-made Data missing: single=%v split=%v", hasData(w.Namespace, "demo.extra"), hasData(loaded.Namespace, "demo.extra"))
	}
	if !hasTypeValues(w.Namespace, "demo.grade", []string{"A", "B"}) || !hasTypeValues(loaded.Namespace, "demo.grade", []string{"A", "B"}) {
		t.Fatalf("type values differ across placements")
	}
}

func hasData(ns semantic.Namespace, id string) bool {
	for i := range ns.Data {
		if string(ns.Data[i].ID) == id {
			return true
		}
	}
	return false
}

func hasTypeValues(ns semantic.Namespace, id string, values []string) bool {
	for i := range ns.Types {
		if string(ns.Types[i].ID) != id {
			continue
		}
		if len(ns.Types[i].Values) != len(values) {
			return false
		}
		for j := range values {
			if ns.Types[i].Values[j] != values[j] {
				return false
			}
		}
		return true
	}
	return false
}

// The examples travel with the source in both placements: the single page reads
// them from its own table, the split placement reads the projected example
// Markdown. Both placements check the authored expectations against the same
// evaluator and find no mismatch and no refusal.
func TestBothPlacementsCheckTheSameExamples(t *testing.T) {
	w, _ := lowerMarkdownFile(t, filepath.Join("fixtures", "integration.tei.md"))
	if len(w.Examples) != 1 || len(w.Examples[0].Expectations) == 0 {
		t.Fatalf("single page examples = %+v", w.Examples)
	}
	checks, mismatches, err := w.CheckExamples(w.Examples)
	if err != nil {
		t.Fatalf("single page check: %v", err)
	}
	if len(mismatches) != 0 || checks == 0 {
		t.Fatalf("single page: checks=%d mismatches=%+v", checks, mismatches)
	}

	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project authoring: %v", err)
	}
	examples, err := ProjectExamples(w, w.Examples)
	if err != nil {
		t.Fatalf("project examples: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_examples_placement\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.at_most\n    use: tei.number.at-most\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring+"```\n\n"+examples), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "demo")
	if err != nil {
		t.Fatalf("load split placement: %v", err)
	}
	if len(loaded.Examples) != 1 {
		t.Fatalf("split placement examples = %+v", loaded.Examples)
	}
	checks2, mismatches2, err := loaded.CheckExamples(loaded.Examples)
	if err != nil {
		t.Fatalf("split placement check: %v", err)
	}
	if len(mismatches2) != 0 {
		t.Fatalf("split placement mismatches = %+v", mismatches2)
	}
	if checks2 != checks {
		t.Fatalf("checks differ: single=%d split=%d", checks, checks2)
	}
}
