package semantic_test

import (
	"testing"

	"tei/internal/semantic"
)

// Two example cells state the same value when a table repeats one example
// (section 8.1: one example is stated once). Which cells are the same value is
// section 8.3's writing per type together with section 8.4's rule that a
// number and a text are different values.
//
// The expectations are read from those sections, not from the code. Before this,
// only a decimal could be compared: two dates, two quoted texts and two truths
// were every one of them "not a decimal", so a repeated example of those types
// was read as two different examples and the table was accepted.
func TestATypedCellIsComparedByItsOwnWriting(t *testing.T) {
	for _, tc := range []struct {
		name  string
		left  string
		right string
		same  bool
	}{
		{"two decimals that spell the same number", "0", "0.0", true},
		{"two different decimals", "1", "2", false},
		{"two cells of the same date", "2026-04-01", "2026-04-01", true},
		{"two different dates", "2026-04-01", "2026-04-02", false},
		{"two cells of the same quoted text", `"A-100"`, `"A-100"`, true},
		{"two different quoted texts", `"A-100"`, `"B-200"`, false},
		{"two cells of the same truth", "true", "true", true},
		{"two different truths", "true", "false", false},
		// Section 8.4: a number and a text of the same characters are two
		// values, and a date is not the decimal its digits spell.
		{"a number and its quotation", "100", `"100"`, false},
		{"a date and its digits", "2026-04-01", "20260401", false},
		{"a truth and the number one", "true", "1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := semantic.SameOperatorCaseValue(tc.left, tc.right); got != tc.same {
				t.Fatalf("%q and %q: same=%v, want %v", tc.left, tc.right, got, tc.same)
			}
		})
	}
}

// The one-record example form reports a repeated typed example as a duplicate,
// just as it does for a decimal, because the comparison reads the writing.
func TestATypedExampleCellIsComparedInTheExampleState(t *testing.T) {
	left := semantic.OperatorCase{Value: "2026-04-01"}
	right := semantic.OperatorCase{Value: "2026-04-01"}
	if !semantic.SameOperatorCaseStates(left, right) {
		t.Fatal("two cells of the same date were read as different examples")
	}
	other := semantic.OperatorCase{Value: "2026-04-02"}
	if semantic.SameOperatorCaseStates(left, other) {
		t.Fatal("two cells of different dates were read as the same example")
	}
}
