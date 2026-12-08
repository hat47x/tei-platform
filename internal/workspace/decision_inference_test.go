package workspace

import (
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
)

// These tests apply a decision table to records written by hand. The expected
// outcomes are written here from the table, before the inference runs.
//
// The table is the design document's discount decision:
//
//	row 1  standard  [0, 10000)   0
//	row 2  standard  [10000, +inf) 5
//	row 3  premium   [0, +inf)    10

func discountDecisionTable() DecisionTable {
	return DecisionTable{
		File:      "semantic/sales/discount.tei.md",
		Operator:  core.MustCanonicalID("sales.rate"),
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			{Name: "member_class", Input: semantic.OperatorInputDeclaration{Name: "member_class", Type: semantic.OperatorInputText}},
			{Name: "purchase_amount", Input: semantic.OperatorInputDeclaration{Name: "purchase_amount", Type: semantic.OperatorInputNumber}},
		},
		Rows: []DecisionTableRow{
			{
				Conditions: []DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: mustDecisionRange("0", true, "10000", false)},
				},
				Answer: "0",
			},
			{
				Conditions: []DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: mustDecisionRange("10000", true, "", false)},
				},
				Answer: "5",
			},
			{
				Conditions: []DecisionCellValue{
					{Kind: syntax.DecisionCellExactValue, ExactValue: "premium"},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: mustDecisionRange("0", true, "", false)},
				},
				Answer: "10",
			},
		},
	}
}

func mustDecisionRange(lower string, lowerClosed bool, upper string, upperClosed bool) syntax.DecisionRange {
	value := syntax.DecisionRange{LowerClosed: lowerClosed, UpperClosed: upperClosed}
	if lower != "" {
		lowerValue, ok := new(big.Rat).SetString(lower)
		if !ok {
			panic("bad lower " + lower)
		}
		value.Lower = lowerValue
	}
	if upper != "" {
		upperValue, ok := new(big.Rat).SetString(upper)
		if !ok {
			panic("bad upper " + upper)
		}
		value.Upper = upperValue
	}
	return value
}

func decisionRecord(t *testing.T, memberClass string, amount string) DecisionRecord {
	t.Helper()
	value, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatalf("bad amount %q", amount)
	}
	return DecisionRecord{
		"member_class":    {State: DecisionValuePresent, Text: memberClass},
		"purchase_amount": {State: DecisionValuePresent, Number: value},
	}
}

// The boundary between the two standard rows is 10000: the first row stops
// below it and the second starts there. Both sides are checked, because an
// open and a closed end that disagree would leave the number to no row.
func TestDecisionTableAppliesTheRowWhoseRangeContainsTheRecord(t *testing.T) {
	cases := []struct {
		name    string
		class   string
		amount  string
		outcome DecisionOutcome
		row     int
		answer  string
	}{
		{"a standard member below the boundary", "standard", "9999", DecisionMatched, 1, "0"},
		{"a standard member at zero", "standard", "0", DecisionMatched, 1, "0"},
		{"a standard member at the boundary", "standard", "10000", DecisionMatched, 2, "5"},
		{"a standard member far above", "standard", "1000000", DecisionMatched, 2, "5"},
		{"a premium member at zero", "premium", "0", DecisionMatched, 3, "10"},
		{"a premium member far above", "premium", "999999", DecisionMatched, 3, "10"},
	}
	table := discountDecisionTable()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inference, err := ApplyDecisionTable(table, decisionRecord(t, tc.class, tc.amount))
			if err != nil {
				t.Fatalf("apply: %v", err)
			}
			if inference.Outcome != tc.outcome {
				t.Fatalf("outcome = %q, want %q", inference.Outcome, tc.outcome)
			}
			if inference.Row != tc.row {
				t.Fatalf("row = %d, want %d", inference.Row, tc.row)
			}
			if inference.Answer != tc.answer {
				t.Fatalf("answer = %q, want %q", inference.Answer, tc.answer)
			}
		})
	}
}

// A record that holds every value the table reads and matches no row is a real
// no-match: the table says so about that record. It is not a permission, and it
// is not a claim about other records.
func TestDecisionTableSaysNoRowAppliesToACoveredRecord(t *testing.T) {
	table := discountDecisionTable()
	// A member class the table does not write matches no row.
	inference, err := ApplyDecisionTable(table, decisionRecord(t, "gold", "5000"))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionNoMatch {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionNoMatch)
	}
	if inference.Row != 0 || inference.Answer != "" {
		t.Fatalf("inference = %+v, want no row and no answer", inference)
	}
}

// A record that holds no value for an input the table reads leaves the
// question open: no row can be shown to apply, and none can be shown not to.
// It is undecided, not no-match.
func TestDecisionTableSaysUndecidedForAnEmptyValue(t *testing.T) {
	table := discountDecisionTable()
	record := DecisionRecord{
		"member_class":    {State: DecisionValuePresent, Text: "standard"},
		"purchase_amount": {State: DecisionValueNull},
	}
	inference, err := ApplyDecisionTable(table, record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Missing) != 1 || inference.Missing[0] != "purchase_amount" {
		t.Fatalf("missing = %v, want [purchase_amount]", inference.Missing)
	}
}

// A value nobody read also leaves the question open, and the inference says
// which: reading more could settle it, so it is named as unread before the
// values the record does not hold.
func TestDecisionTableSaysUndecidedForAnUnreadValue(t *testing.T) {
	table := discountDecisionTable()
	record := DecisionRecord{
		"member_class":    {State: DecisionValueNotFetched},
		"purchase_amount": {State: DecisionValueNull},
	}
	inference, err := ApplyDecisionTable(table, record)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Unread) != 1 || inference.Unread[0] != "member_class" {
		t.Fatalf("unread = %v, want [member_class]", inference.Unread)
	}
	if len(inference.Missing) != 1 || inference.Missing[0] != "purchase_amount" {
		t.Fatalf("missing = %v, want [purchase_amount] kept beside the unread one", inference.Missing)
	}
}

// Two rows that both accept the record are reported as a conflict, never
// resolved by the order they are written in.
func TestDecisionTableReportsAConflictWithoutPickingARow(t *testing.T) {
	table := discountDecisionTable()
	// Add a row that overlaps row 1 for standard members from 5000 up.
	table.Rows = append(table.Rows, DecisionTableRow{
		Conditions: []DecisionCellValue{
			{Kind: syntax.DecisionCellExactValue, ExactValue: "standard"},
			{Kind: syntax.DecisionCellNumberRange, RangeValue: mustDecisionRange("5000", true, "8000", true)},
		},
		Answer: "3",
	})
	inference, err := ApplyDecisionTable(table, decisionRecord(t, "standard", "6000"))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionConflict {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionConflict)
	}
	if len(inference.Rows) != 2 || inference.Rows[0] != 1 || inference.Rows[1] != 4 {
		t.Fatalf("rows = %v, want [1 4]", inference.Rows)
	}
	if inference.Row != 0 || inference.Answer != "" {
		t.Fatalf("inference = %+v, want no chosen row", inference)
	}
}

// An open end means exactly that: a record on the open end is outside the
// range, and a record above every written end matches nothing.
func TestDecisionTableKeepsOpenAndClosedEndsApart(t *testing.T) {
	table := DecisionTable{
		Operator:  core.MustCanonicalID("sales.rate_for_amount"),
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			{Name: "purchase_amount", Input: semantic.OperatorInputDeclaration{Name: "purchase_amount", Type: semantic.OperatorInputNumber}},
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: mustDecisionRange("0", true, "10000", false)}}, Answer: "0"},
		},
	}
	amount := func(value string) DecisionRecord {
		number, ok := new(big.Rat).SetString(value)
		if !ok {
			t.Fatalf("bad amount %q", value)
		}
		return DecisionRecord{"purchase_amount": {State: DecisionValuePresent, Number: number}}
	}
	// 9999 is inside, 10000 is the open end and is outside.
	inside, err := ApplyDecisionTable(table, amount("9999"))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inside.Outcome != DecisionMatched {
		t.Fatalf("9999: outcome = %q, want matched", inside.Outcome)
	}
	atEnd, err := ApplyDecisionTable(table, amount("10000"))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if atEnd.Outcome != DecisionNoMatch {
		t.Fatalf("10000: outcome = %q, want no-match (the range's upper end is open)", atEnd.Outcome)
	}
}

// A hit policy the inference does not decide is refused, not guessed.
// A policy the inference does not decide is refused rather than guessed. The
// syntax reads `unique` and `first`, and this inference decides both, so the
// test states a policy neither reads: the point is that the inference never
// invents a rule for a policy it was not written for.
func TestDecisionInferenceRefusesAHitPolicyItDoesNotDecide(t *testing.T) {
	table := discountDecisionTable()
	table.HitPolicy = syntax.DecisionHitPolicy("collect")
	if _, err := ApplyDecisionTable(table, decisionRecord(t, "standard", "5000")); err == nil {
		t.Fatalf("apply succeeded for the hit policy collect; want a refusal")
	}
}

// The answer carries the reason for every row, so a business reader can see
// which condition of each row held and which did not. The expected reasons are
// written here from the table: for a standard member buying 5000, row 1 holds
// on both conditions, row 2 fails on the amount, row 3 fails on the class.
func TestDecisionInferenceSaysWhyEachRowDoesNotApply(t *testing.T) {
	inference, err := ApplyDecisionTable(discountDecisionTable(), decisionRecord(t, "standard", "5000"))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if len(inference.Reasons) != 3 {
		t.Fatalf("reasons = %d, want one per row", len(inference.Reasons))
	}
	want := []struct {
		row     int
		applies bool
		class   bool
		amount  bool
	}{
		{1, true, true, true},
		{2, false, true, false},
		{3, false, false, true},
	}
	for i, tc := range want {
		reason := inference.Reasons[i]
		if reason.Row != tc.row {
			t.Fatalf("reason %d is for row %d, want %d", i, reason.Row, tc.row)
		}
		if reason.Applies != tc.applies {
			t.Fatalf("row %d applies = %v, want %v", reason.Row, reason.Applies, tc.applies)
		}
		if len(reason.Conditions) != 2 {
			t.Fatalf("row %d has %d conditions, want 2", reason.Row, len(reason.Conditions))
		}
		if got := reason.Conditions[0].Matched; got != tc.class {
			t.Fatalf("row %d class matched = %v, want %v", reason.Row, got, tc.class)
		}
		if got := reason.Conditions[1].Matched; got != tc.amount {
			t.Fatalf("row %d amount matched = %v, want %v", reason.Row, got, tc.amount)
		}
	}
	// A reason states the condition in the words of the table and the value the
	// record holds, so the reader can compare the two.
	first := inference.Reasons[0].Conditions[1]
	if got, want := first.Stated, "[0, 10000)"; got != want {
		t.Fatalf("stated condition = %q, want %q", got, want)
	}
	if got, want := first.Held, "5000"; got != want {
		t.Fatalf("held value = %q, want %q", got, want)
	}
	// A text is rendered the way the table writes it, with its quotes.
	if got, want := inference.Reasons[0].Conditions[0].Held, `"standard"`; got != want {
		t.Fatalf("held text = %q, want %q", got, want)
	}
}
