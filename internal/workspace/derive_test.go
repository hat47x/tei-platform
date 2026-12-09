package workspace

import (
	"strings"
	"testing"

	"tei/internal/core"
)

// A derived input is the conjunction of the rules the decision names. This file
// fixes what a record makes of them, and — as importantly — that a value the
// record does not hold leaves the input undecided instead of being read as
// false.

const deriveMarkdown = "# exception coverage\n\n" + `<!-- tei: decision of governance.exception_coverage unique derives exception_granted from governance.exception.approved_on_is_stated governance.exception.approved_by_is_stated -->
| exception_granted | exception_in_period | answer |
| --- | --- | --- |
| true | true | "exception-covers" |
| false | true | "control-required" |
`

func deriveLoadedWorkspace(t *testing.T) (Result, DecisionTable) {
	t.Helper()
	loaded, err := Load(derivationWorkspace(t, deriveMarkdown))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.DecisionTables) != 1 {
		t.Fatalf("decision tables = %d, want 1", len(loaded.DecisionTables))
	}
	return loaded, loaded.DecisionTables[0]
}

func derivedInput(t *testing.T, inputs []DerivedInput, name string) DerivedInput {
	t.Helper()
	for _, input := range inputs {
		if input.Input == name {
			return input
		}
	}
	t.Fatalf("input %q was not derived: %+v", name, inputs)
	return DerivedInput{}
}

// TestDeriveInputsConjoinsTheRules checks that every rule satisfied makes the
// input true.
func TestDeriveInputsConjoinsTheRules(t *testing.T) {
	loaded, table := deriveLoadedWorkspace(t)
	record := Record{
		"governance.exception.approved_on": "2026-03-15",
		"governance.exception.approved_by": "suzuki",
	}
	values, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatal(err)
	}
	if got := values["exception_granted"]; got != "true" {
		t.Fatalf("exception_granted = %q, want true (%+v)", got, derived)
	}
}

// TestDeriveInputsNullMakesTheInputFalse checks that a value the record holds as
// empty makes the presence rule not satisfied, so the input is false.
func TestDeriveInputsNullMakesTheInputFalse(t *testing.T) {
	loaded, table := deriveLoadedWorkspace(t)
	record := Record{
		"governance.exception.approved_on": "2026-03-15",
		"governance.exception.approved_by": "",
	}
	values, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatal(err)
	}
	if got := values["exception_granted"]; got != "false" {
		t.Fatalf("exception_granted = %q, want false (%+v)", got, derived)
	}
}

// TestDeriveInputsUnreadValueKeepsTheInputUndecided checks that an attribute the
// record does not hold leaves the input undecided: the reader did not read it,
// which is not the same as the record holding nothing, and the input must not be
// written as false.
func TestDeriveInputsUnreadValueKeepsTheInputUndecided(t *testing.T) {
	loaded, table := deriveLoadedWorkspace(t)
	record := Record{
		"governance.exception.approved_on": "2026-03-15",
	}
	values, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatal(err)
	}
	if _, filled := values["exception_granted"]; filled {
		t.Fatalf("exception_granted was filled from an unread value: %v", values)
	}
	input := derivedInput(t, derived, "exception_granted")
	if input.Value != "" || input.Undecided == "" {
		t.Fatalf("derived input = %+v, want undecided with a reason", input)
	}
	if !strings.Contains(input.Undecided, "approved_by_is_stated") {
		t.Fatalf("the undecided reason does not name the rule it could not decide: %q", input.Undecided)
	}
}

// TestDeriveInputsReportsTheRulesItEvaluated checks that the answer names the
// rules, so a reader can check the derivation without reading the decision's
// mark again.
func TestDeriveInputsReportsTheRulesItEvaluated(t *testing.T) {
	loaded, table := deriveLoadedWorkspace(t)
	_, derived, err := DeriveInputs(loaded, table, Record{
		"governance.exception.approved_on": "2026-03-15",
		"governance.exception.approved_by": "suzuki",
	})
	if err != nil {
		t.Fatal(err)
	}
	input := derivedInput(t, derived, "exception_granted")
	want := []core.CanonicalID{
		"governance.exception.approved_on_is_stated",
		"governance.exception.approved_by_is_stated",
	}
	if len(input.Rules) != len(want) {
		t.Fatalf("rules = %v, want %v", input.Rules, want)
	}
	for index := range want {
		if input.Rules[index] != want[index] {
			t.Fatalf("rules = %v, want %v", input.Rules, want)
		}
	}
}
