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
	if len(table.Derivations) != 2 {
		t.Fatalf("derivations = %+v, want two (granted and in_period)", table.Derivations)
	}
	var grantedDerivation, periodDerivation *DecisionDerivation
	for index := range table.Derivations {
		switch table.Derivations[index].Input {
		case "exception_granted":
			grantedDerivation = &table.Derivations[index]
		case "exception_in_period":
			periodDerivation = &table.Derivations[index]
		}
	}
	if grantedDerivation == nil || periodDerivation == nil {
		t.Fatalf("derivations = %+v, want exception_granted and exception_in_period", table.Derivations)
	}
	if len(periodDerivation.Rules) != 2 {
		t.Fatalf("in_period rules = %v, want the two period rules", periodDerivation.Rules)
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
