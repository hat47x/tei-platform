package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Aggregates are row-scoped operators: sum and count decide over the relation,
// not per row. The expected answers come from fixtures/expected.aggregates.json.
func TestAggregatesMatchIndependentExpected(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	b, err := os.ReadFile(filepath.Join("fixtures", "expected.aggregates.json"))
	if err != nil {
		t.Fatalf("expected: %v", err)
	}
	var expected map[string]map[string]expectedDecision
	if err := json.Unmarshal(b, &expected); err != nil {
		t.Fatalf("expected json: %v", err)
	}
	for rowsFile, rules := range expected {
		rows, err := LoadRowsFile(filepath.Join("fixtures", rowsFile))
		if err != nil {
			t.Fatalf("load %s: %v", rowsFile, err)
		}
		for ruleID, want := range rules {
			got, err := w.Decide(ruleID, rows)
			if err != nil {
				t.Fatalf("decide %s over %s: %v", ruleID, rowsFile, err)
			}
			if got.State != want.State || got.Reason != want.Reason || got.Coverage != want.Coverage {
				t.Fatalf("%s over %s = %+v, want %+v", ruleID, rowsFile, got, want)
			}
		}
	}
}

// Without an explicit absent mapping the sum is not known: zero is a value the
// record stated or the declaration declared, never a default.
func TestSumWithoutAbsentMappingIsUndecided(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.amount": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
		{"sales.order_line.amount": {Kind: ValueAbsent}, "sales.order_line.limit": {Kind: ValueNumber, Number: 10}},
	}, Coverage: CoverageComplete}}
	got, err := w.Decide("sales.order_line.total_at_most_strict", rows)
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if got.State != StateUndecided || got.Reason != "value-absent-at-row-2" {
		t.Fatalf("got = %+v", got)
	}
}

// The rows of one relation must state one limit; two limits would be a
// different question, so they are refused rather than compared with one.
func TestAggregateRefusesDifferingLimits(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "aggregates.demo.dsl"))
	rows := Rows{"sales.order_line": RowSet{Rows: []Row{
		{"sales.order_line.amount": {Kind: ValueNumber, Number: 3}, "sales.order_line.limit": {Kind: ValueNumber, Number: 8}},
		{"sales.order_line.amount": {Kind: ValueNumber, Number: 5}, "sales.order_line.limit": {Kind: ValueNumber, Number: 9}},
	}, Coverage: CoverageComplete}}
	_, err := w.Decide("sales.order_line.total_at_most", rows)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATION" || !strings.Contains(ds.Items[0].Message, "different limits") {
		t.Fatalf("err = %v", err)
	}
}
