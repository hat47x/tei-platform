package dslsurface

import (
	"path/filepath"
	"testing"
)

// The partial-read policy does not depend on a per-record operator: a row-scoped
// operator that states `refutes on some rows` settles on a counterexample it saw
// even when other rows were not read, while a witness-free universal stays
// undecided. This is the demonstration that survives if D5 option A removes the
// per-record form.
func TestRowScopedRefutationSettlesOnPartialRead(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	rows, err := LoadRowsFile(filepath.Join("fixtures", "rows.aggregates.partial.json"))
	if err != nil {
		t.Fatalf("load rows: %v", err)
	}

	got, err := w.Decide("sales.order_line.total_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateNotSatisfied || got.Reason != "counterexample-in-rows" || got.Coverage != CoveragePartial {
		t.Fatalf("row-scoped refutation on partial rows: %+v", got)
	}

	got, err = w.Decide("sales.order_line.count_at_most", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || got.Reason != "rows-partially-read" || got.Coverage != CoveragePartial {
		t.Fatalf("no witness on partial rows: %+v", got)
	}
}
