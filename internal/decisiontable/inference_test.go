package decisiontable

// The evaluator moved here from internal/workspace so that the fixed-World API
// build could stop linking the loader (see internal/decisiontable/types.go).
// It carried no tests of its own: every finding about it was made through a
// caller. These tests pin the meanings the package's own comments state,
// because a refactor that moved the code re-defined them here and nothing was
// holding them in place.
//
// Each test names the comment it holds to, so a change that breaks the meaning
// points at the sentence that has to be rewritten with it.

import (
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// numberInput builds one number condition column.
func numberInput(name string) DecisionInput {
	return DecisionInput{
		Name:  name,
		Input: semantic.OperatorInputDeclaration{Type: semantic.OperatorInputNumber},
	}
}

// textInput builds one text condition column.
func textInput(name string) DecisionInput {
	return DecisionInput{
		Name:  name,
		Input: semantic.OperatorInputDeclaration{Type: semantic.OperatorInputText},
	}
}

// closedRange states "[lower, upper]".
func closedRange(t *testing.T, lower, upper string) DecisionRange {
	t.Helper()
	return DecisionRange{
		Lower:       rat(t, lower),
		LowerClosed: true,
		Upper:       rat(t, upper),
		UpperClosed: true,
	}
}

// rat parses an exact decimal. The tests use it instead of a float so the
// range comparison is exact, the way the evaluator does it.
func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("%q is not an exact decimal", s)
	}
	return r
}

// presentNumber states a value the record holds.
func presentNumber(t *testing.T, s string) DecisionInputValue {
	t.Helper()
	return DecisionInputValue{State: DecisionValuePresent, Number: rat(t, s)}
}

// presentText states a text value the record holds.
func presentText(s string) DecisionInputValue {
	return DecisionInputValue{State: DecisionValuePresent, Text: s}
}

// twoRowTable is the smallest table that can match, not match, or conflict:
// one number input and two rows that a single value can both satisfy.
func twoRowTable(t *testing.T) DecisionTable {
	t.Helper()
	return DecisionTable{
		Operator:  core.CanonicalID("decision-shipping-band"),
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{numberInput("weight")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")}}, Answer: "light"},
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "10", "20")}}, Answer: "heavy"},
		},
	}
}

// "matched: exactly one row applies, and the record holds every value the
// row's conditions need"
func TestApplyDecisionTableMatchesExactlyOneRow(t *testing.T) {
	table := twoRowTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "5")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionMatched {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionMatched)
	}
	// The row number is counted from 1, as a business reader counts rows.
	if inference.Row != 1 {
		t.Fatalf("row = %d, want 1", inference.Row)
	}
	if inference.Answer != "light" {
		t.Fatalf("answer = %q, want %q", inference.Answer, "light")
	}
}

// "no-match: the record holds every value the table reads, and no row applies"
func TestApplyDecisionTableReportsNoMatch(t *testing.T) {
	table := twoRowTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "25")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionNoMatch {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionNoMatch)
	}
	// A no-match names no answer: it says no row applies, not what the answer is.
	if inference.Answer != "" {
		t.Fatalf("a no-match carried the answer %q", inference.Answer)
	}
	if inference.Row != 0 {
		t.Fatalf("a no-match carried the row %d", inference.Row)
	}
}

// "conflict: more than one row applies; unique needs exactly one"
//
// The rows are written so a single value satisfies both. The table's own order
// is not a priority, so unique must report the conflict rather than taking the
// first row.
func TestApplyDecisionTableReportsConflictRatherThanTakingTheFirstRow(t *testing.T) {
	table := twoRowTable(t)
	// 10 is closed on both ends of both rows, so both rows apply.
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "10")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionConflict {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionConflict)
	}
	want := []int{1, 2}
	if len(inference.Rows) != len(want) {
		t.Fatalf("conflict rows = %v, want %v", inference.Rows, want)
	}
	for i := range want {
		if inference.Rows[i] != want[i] {
			t.Fatalf("conflict rows = %v, want %v", inference.Rows, want)
		}
	}
}

// "undecided: a value the table reads is missing or was not read, so whether
// a row applies cannot be told"
//
// A value nobody read and a value the record does not hold both leave the
// question open, but for different reasons: reading again could settle the
// first and cannot settle the second. The inference keeps them apart.
func TestApplyDecisionTableIsUndecidedWhenNothingWasRead(t *testing.T) {
	table := twoRowTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{
		"weight": {State: DecisionValueNotFetched},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Unread) != 1 || inference.Unread[0] != "weight" {
		t.Fatalf("unread = %v, want [weight]", inference.Unread)
	}
	// The unread reason must not be reported as a missing one: the two are
	// different findings.
	if len(inference.Missing) != 0 {
		t.Fatalf("a not-fetched value was reported as missing: %v", inference.Missing)
	}
}

// A value the record holds as null is missing, not unread.
func TestApplyDecisionTableIsUndecidedWhenTheValueIsNull(t *testing.T) {
	table := twoRowTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{
		"weight": {State: DecisionValueNull},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Missing) != 1 || inference.Missing[0] != "weight" {
		t.Fatalf("missing = %v, want [weight]", inference.Missing)
	}
	if len(inference.Unread) != 0 {
		t.Fatalf("a null value was reported as unread: %v", inference.Unread)
	}
}

// "An input the record does not mention at all is the same as one nobody read:
// the caller stated nothing about it, and filling it in from a default would
// answer a question the record does not answer."
func TestApplyDecisionTableTreatsAnUnmentionedInputAsUnread(t *testing.T) {
	table := twoRowTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Unread) != 1 || inference.Unread[0] != "weight" {
		t.Fatalf("unread = %v, want [weight]", inference.Unread)
	}
}

// "A reason that reading more could settle comes before one it could not."
//
// With one unread input and one null input, the unread reason leads because
// reading again could settle it. Reporting the null first would tell the
// caller to stop when there is something left worth reading.
func TestApplyDecisionTableReportsTheUnreadReasonBeforeTheMissingOne(t *testing.T) {
	table := DecisionTable{
		Operator:  core.CanonicalID("decision-two-inputs"),
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{numberInput("a"), numberInput("b")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{
				{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")},
				{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")},
			}, Answer: "both"},
		},
	}
	inference, err := ApplyDecisionTable(table, DecisionRecord{
		"a": {State: DecisionValueNull},
		"b": {State: DecisionValueNotFetched},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionUndecided {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionUndecided)
	}
	if len(inference.Unread) != 1 || inference.Unread[0] != "b" {
		t.Fatalf("unread = %v, want [b]", inference.Unread)
	}
	if len(inference.Missing) != 1 || inference.Missing[0] != "a" {
		t.Fatalf("missing = %v, want [a]", inference.Missing)
	}
}

// The ends of a range are kept apart: "keeping the open and closed ends of the
// range apart". A value on an open end is outside.
func TestDecisionRangeContainsKeepsTheOpenEndOut(t *testing.T) {
	r := DecisionRange{
		Lower:       rat(t, "0"),
		LowerClosed: false, // (0
		Upper:       rat(t, "10"),
		UpperClosed: true, // 10]
	}
	if decisionRangeContains(r, rat(t, "0")) {
		t.Fatal("an open lower end accepted its own bound")
	}
	if !decisionRangeContains(r, rat(t, "10")) {
		t.Fatal("a closed upper end rejected its own bound")
	}
	if !decisionRangeContains(r, rat(t, "5")) {
		t.Fatal("a value inside the range was rejected")
	}
}

// A text input compares as the exact written value: '"' + value + '"'.
func TestApplyDecisionTableMatchesATextInputExactly(t *testing.T) {
	table := DecisionTable{
		Operator:  core.CanonicalID("decision-shipping-mode"),
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{textInput("mode")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellExactValue, ExactValue: "express"}}, Answer: "fast"},
		},
	}
	inference, err := ApplyDecisionTable(table, DecisionRecord{"mode": presentText("express")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionMatched {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionMatched)
	}

	// A different text is a no-match, not a near value.
	inference, err = ApplyDecisionTable(table, DecisionRecord{"mode": presentText("Express")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionNoMatch {
		t.Fatalf("a differently cased text was accepted: outcome = %q", inference.Outcome)
	}
}

// "A record with a value of the wrong type for the input is refused rather than
// read as a near value."
func TestApplyDecisionTableRefusesAValueOfTheWrongKind(t *testing.T) {
	table := twoRowTable(t)
	// The input is a number; the record states a text.
	_, err := ApplyDecisionTable(table, DecisionRecord{
		"weight": {State: DecisionValuePresent, Text: "5"},
	})
	if err == nil {
		t.Fatal("a text was read as a number")
	}
}

// A hit policy this inference does not decide is refused, not guessed at.
// A policy this evaluator does not decide is refused rather than guessed. `first`
// is decided (inference_first_test.go pins its meaning), so the test states a
// policy the syntax does not read either.
func TestApplyDecisionTableRefusesAnUndecidedHitPolicy(t *testing.T) {
	table := twoRowTable(t)
	table.HitPolicy = DecisionHitPolicy("collect")
	_, err := ApplyDecisionTable(table, recordWithWeight(t, "5"))
	if err == nil {
		t.Fatal("an unsupported hit policy was decided anyway")
	}
}

// recordWithWeight states one present number value.
func recordWithWeight(t *testing.T, s string) DecisionRecord {
	t.Helper()
	return DecisionRecord{"weight": presentNumber(t, s)}
}

// Every condition is reported, not only the one that failed: "Every condition
// is reported, not just the first that failed".
func TestApplyDecisionTableReportsEveryCondition(t *testing.T) {
	table := DecisionTable{
		Operator:  core.CanonicalID("decision-two-inputs"),
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{numberInput("a"), numberInput("b")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{
				{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")},
				{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")},
			}, Answer: "both"},
		},
	}
	// a holds, b does not.
	inference, err := ApplyDecisionTable(table, DecisionRecord{
		"a": presentNumber(t, "5"),
		"b": presentNumber(t, "50"),
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Outcome != DecisionNoMatch {
		t.Fatalf("outcome = %q, want %q", inference.Outcome, DecisionNoMatch)
	}
	if len(inference.Reasons) != 1 {
		t.Fatalf("reasons = %d rows, want 1", len(inference.Reasons))
	}
	if len(inference.Reasons[0].Conditions) != 2 {
		t.Fatalf("the row reported %d conditions, want both: %+v",
			len(inference.Reasons[0].Conditions), inference.Reasons[0].Conditions)
	}
	if !inference.Reasons[0].Conditions[0].Matched {
		t.Fatal("the condition that held was reported as not matching")
	}
	if inference.Reasons[0].Conditions[1].Matched {
		t.Fatal("the condition that failed was reported as matching")
	}
}
