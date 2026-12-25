package dslsurface

import (
	"strings"
	"testing"

	"tei/internal/semantic/validationeval"
)

// The reference's row-set coverage vocabulary is complete/partial. The
// product's third name, unestablished (#8748), qualifies a read whose range
// could not be established at all (no realization, no mapping, more than one
// candidate). A row set this reference loads states how much of the relation
// was read, not whether the read range was established, so it does not name
// unestablished. This test pins that boundary against the product's own
// constants rather than against a copy of the words.
func TestReferenceCoverageVocabularyBoundary(t *testing.T) {
	if CoverageComplete != string(validationeval.CoverageComplete) {
		t.Fatalf("complete drifted from the product: %q", CoverageComplete)
	}
	if CoveragePartial != string(validationeval.CoveragePartial) {
		t.Fatalf("partial drifted from the product: %q", CoveragePartial)
	}
	if CoverageComplete == string(validationeval.CoverageUnestablished) ||
		CoveragePartial == string(validationeval.CoverageUnestablished) {
		t.Fatalf("the reference names unestablished as a row coverage")
	}

	w := lowerFiles(t, "fixtures/sales.demo.dsl")
	rows := Rows{"sales.order_line": RowSet{
		Rows:     []Row{{"sales.order_line.quantity": {Kind: ValueNumber, Number: 3}}},
		Coverage: string(validationeval.CoverageUnestablished),
	}}
	diags := ValidateRows(w, rows)
	if len(diags) != 1 || diags[0].Code != "E_ROWS_COVERAGE" {
		t.Fatalf("ValidateRows diags = %v", diags)
	}
	_, err := w.Decide("sales.order_line.quantity_positive", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_ROWS_COVERAGE" || !strings.Contains(ds.Items[0].Message, "unestablished") {
		t.Fatalf("Decide err = %v", err)
	}
}
