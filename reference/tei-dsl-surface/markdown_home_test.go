package dslsurface

import (
	"path/filepath"
	"testing"
)

// One Markdown home page can carry the whole source for the reference: a `tei`
// region with the namespace, type, two Data, a Relation, an operator and its
// implementation, a rule, and an example table with its mark. The reference reads
// all of it from the one file. The PRODUCT does not accept this layout: a
// `semantic/*.tei.md` is a rule authoring source and refuses `type`/`data`
// declarations (see TestSingleMarkdownHomePageIsARefusedProductLayout in cmd/tei).
func TestSingleMarkdownHomePageCarriesTheWholeSource(t *testing.T) {
	w, raw := lowerMarkdownFile(t, filepath.Join("fixtures", "integration.tei.md"))
	_ = raw

	if len(w.Namespace.Types) != 1 {
		t.Fatalf("types = %d, want 1", len(w.Namespace.Types))
	}
	if len(w.Namespace.Data) != 3 {
		t.Fatalf("data = %d, want 3 (macro-made Extra included)", len(w.Namespace.Data))
	}
	if len(w.Operators) != 1 || len(w.Implementations) != 1 {
		t.Fatalf("operators=%d implementations=%d, want 1/1", len(w.Operators), len(w.Implementations))
	}
	if len(w.Rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(w.Rules))
	}
	if len(w.Examples) != 1 || len(w.Examples[0].Rows) != 2 {
		t.Fatalf("examples = %+v, want one table with two rows", w.Examples)
	}

	rows := Rows{"demo.item": RowSet{Rows: []Row{
		{"demo.item.qty": {Kind: ValueNumber, Number: 3}, "demo.item.cap": {Kind: ValueNumber, Number: 8}},
		{"demo.item.qty": {Kind: ValueNumber, Number: 5}, "demo.item.cap": {Kind: ValueNumber, Number: 8}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("demo.item.qty_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateSatisfied || got.Reason != "all-rows-hold" {
		t.Fatalf("decision = %+v", got)
	}

	if _, _, err := w.CheckExamples(w.Examples); err != nil {
		t.Fatalf("check examples: %v", err)
	}

	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	if len(native) == 0 {
		t.Fatalf("empty native projection")
	}
}
