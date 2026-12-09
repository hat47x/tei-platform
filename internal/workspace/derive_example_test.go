package workspace

import (
	"path/filepath"
	"testing"
)

// TestDeriveInputsAgainstTheRegulationExample checks the shipped example: its
// decision table states the derivation, the rules and their implementations are
// declared, and a record that states who approved what derives the input.
func TestDeriveInputsAgainstTheRegulationExample(t *testing.T) {
	loaded, err := Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var table DecisionTable
	found := false
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == "governance.exception_coverage" {
			table, found = candidate, true
		}
	}
	if !found {
		t.Fatal("the example states no governance.exception_coverage decision")
	}
	if len(table.Derivations) != 1 {
		t.Fatalf("derivations = %+v, want one", table.Derivations)
	}
	record := Record{
		"governance.exception.approved_on":  "2026-03-15",
		"governance.exception.approved_by":  "suzuki",
		"governance.exception.requested_by": "sato",
	}
	values, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if got := values["exception_granted"]; got != "true" {
		t.Fatalf("exception_granted = %q, want true (%+v)", got, derived)
	}
}
