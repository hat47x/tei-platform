package decisiontable

import "testing"

// A decision may state that it is applied after another, and that the earlier
// answer feeds one of its inputs (§61, §78). The caller still has to name a row
// item for every input, including the fed one, because the record is built from
// the row before any predecessor is decided.
//
// That item's value must never answer the decision. The feed is the only way the
// input gets a value: when the predecessor does not answer, the input reads as
// not fetched. A value left behind from the caller's record would answer from
// something the table said comes from the earlier decision -- silently, and
// wrongly.
//
// The shared evaluator resets the fed input before it considers the predecessor's
// answer (order.go). This file pins that, because it is what lets a read over
// real rows pass a placeholder item for a fed input (which the real-database path
// must, and which `tei view` would have to): without the reset, that
// placeholder would leak into the answer.

// feedTable is the later decision: it reads amount and band, and states that
// the earlier decision's answer feeds band.
func feedTable(t *testing.T) DecisionTable {
	t.Helper()
	return DecisionTable{
		Operator:  "sales.final_rate",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			numberInput("purchase_amount"),
			numberInput("band"),
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10000")}, {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "1", "1")}}, Answer: "10"},
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10000")}, {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "2", "2")}}, Answer: "20"},
		},
		After: []DecisionFeed{{Operator: "sales.rate", Takes: "band"}},
	}
}

// rateTable is the earlier decision. It reads amount and answers a band.
func rateTable(t *testing.T) DecisionTable {
	t.Helper()
	return DecisionTable{
		Operator:  "sales.rate",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{numberInput("purchase_amount")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10000")}}, Answer: "1"},
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "10000", "99999")}}, Answer: "2"},
		},
	}
}

// The predecessor answers, so the fed input takes the earlier answer and the
// later decision answers from it -- not from whatever the caller passed.
func TestOrderedDecisionTakesThePredecessorAnswerOverTheCallersValue(t *testing.T) {
	tables := DecisionTables{feedTable(t), rateTable(t)}
	// The caller passes band = 2, which would select the second row. The earlier
	// decision answers 1 for amount 5000, so the first row must answer.
	record := DecisionRecord{
		"purchase_amount": presentNumber(t, "5000"),
		"band":            presentNumber(t, "2"),
	}
	inference, err := ApplyOrderedDecision(tables, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Inference.Row, 1; got != want {
		t.Fatalf("answered row %d (answer %q), want row %d from the earlier answer 1; the caller's band=2 would have answered row 2",
			got, inference.Inference.Answer, want)
	}
	if got, want := inference.Inference.Answer, "10"; got != want {
		t.Fatalf("answer = %q, want %q", got, want)
	}
}

// The predecessor does not answer for this record, so the fed input reads as not
// fetched: the caller's value is discarded and the later decision is undecided
// rather than answered from a placeholder.
func TestOrderedDecisionDiscardsTheCallersValueWhenThePredecessorCannotAnswer(t *testing.T) {
	tables := DecisionTables{feedTable(t), rateTable(t)}
	// The earlier decision reads purchase_amount; a value out of its rows leaves
	// it undecided is not possible here (a gap is no-match). Use a NULL instead,
	// which leaves the earlier decision undecided.
	record := DecisionRecord{
		"purchase_amount": DecisionInputValue{State: DecisionValueNull},
		"band":            presentNumber(t, "1"),
	}
	inference, err := ApplyOrderedDecision(tables, "sales.final_rate", record, nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	// The earlier decision cannot answer, so the fed input is unread.
	if got, want := inference.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("outcome = %q, want %q: the caller's band=1 must not answer for a predecessor that could not",
			got, want)
	}
	if len(inference.Inference.Unread) != 1 || inference.Inference.Unread[0] != "band" {
		t.Fatalf("unread = %v, want [band]", inference.Inference.Unread)
	}
	// And it must be the predecessor that did not answer, with nothing offered.
	if len(inference.Predecessors) != 1 {
		t.Fatalf("predecessors = %d, want 1", len(inference.Predecessors))
	}
	if inference.Predecessors[0].Offered {
		t.Fatalf("the predecessor offered an answer it did not have")
	}
}
