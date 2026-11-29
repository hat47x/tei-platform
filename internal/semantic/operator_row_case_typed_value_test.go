package semantic_test

import (
	"testing"

	"tei/internal/semantic"
)

// Section 8.1 refuses two row examples that state the same rows, whatever their
// answers: one example is stated once. Row cells are not all numbers now — a
// presence cell states `present`/`absent`, a text is quoted, a day is
// YYYY-MM-DD, a truth is `true`/`false` — so equality has to read the cell the
// way the type's writing does, not only as a decimal.
//
// Measured on main before this fix: two identical tables whose cells wrote
// `present` were not recognised as the same example, because the comparison
// fell through to the decimal parser and returned false for a non-decimal cell.
func TestTwoRowExamplesWithTypedCellsAreTheSameExample(t *testing.T) {
	for _, tc := range []struct {
		name string
		cell string
	}{
		{name: "a presence word", cell: semantic.OperatorCasePresencePresent},
		{name: "the absent word", cell: semantic.OperatorCasePresenceAbsent},
		{name: "a quoted text", cell: `"A-100"`},
		{name: "a calendar day", cell: "2026-04-01"},
		{name: "the truth true", cell: "true"},
		{name: "the truth false", cell: "false"},
		{name: "a number", cell: "2"},
		{name: "two spellings of one number", cell: "2.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := semantic.OperatorRowCase{
				Rows: []map[string]string{{"value": tc.cell}},
			}
			right := semantic.OperatorRowCase{
				Rows: []map[string]string{{"value": tc.cell}},
			}
			if !semantic.SameOperatorRowCaseStates(left, right) {
				t.Fatalf("two examples whose cells both write %q were read as different examples", tc.cell)
			}
		})
	}
}

// A row that holds no value, a row nobody read, and a written value are three
// different rows, so a table that states one of them is not the same example as
// a table that states another.
func TestRowExamplesThatStateDifferentCellKindsAreDifferent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		left  string
		right string
	}{
		{name: "no value and not read", left: semantic.RowCellNoValue, right: semantic.RowCellNotFetched},
		{name: "no value and a written word", left: semantic.RowCellNoValue, right: semantic.OperatorCasePresenceAbsent},
		{name: "present and absent", left: semantic.OperatorCasePresencePresent, right: semantic.OperatorCasePresenceAbsent},
		{name: "a text and the same characters unquoted", left: `"A-100"`, right: "A-100"},
		{name: "a day and a number", left: "2026-04-01", right: "20260401"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := semantic.OperatorRowCase{Rows: []map[string]string{{"value": tc.left}}}
			right := semantic.OperatorRowCase{Rows: []map[string]string{{"value": tc.right}}}
			if semantic.SameOperatorRowCaseStates(left, right) {
				t.Fatalf("a cell writing %q and a cell writing %q were read as the same value", tc.left, tc.right)
			}
		})
	}
}
