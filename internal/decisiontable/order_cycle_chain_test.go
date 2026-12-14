package decisiontable

import "testing"

// A decision decided inside another one is decided by its own statement: the
// bindings that feed its inputs are the ones its own table states, never the
// caller's record.
//
// Two ways this file pins that. First, a cycle: a reads b's answer and b reads
// a's answer. The caller that builds a record for a fed input passes a
// placeholder -- a row item standing in while the record is built (§89). If a
// predecessor read that placeholder for its own fed input, it would answer from
// a value its table says comes from its own earlier decision, and the cycle
// would appear to answer (§92: measured on real rows).
//
// Second, a chain three deep: c reads b's answer, b reads a's answer. The
// nested predecessor b must receive a's answer through its own order, or the
// chain would answer from whatever the caller happened to leave in the record.

func openEndedRange(t *testing.T) DecisionCellValue {
	t.Helper()
	return DecisionCellValue{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "99999")}
}

func tableOf(t *testing.T, tables DecisionTables, operator string) DecisionTable {
	t.Helper()
	for _, table := range tables {
		if string(table.Operator) == operator {
			return table
		}
	}
	t.Fatalf("no table of %s among the tables given", operator)
	return DecisionTable{}
}

// cycleTables is the ring: a is applied after b and reads band from it, and b
// is applied after a and reads band from it. Both also read amount.
func cycleTables(t *testing.T) DecisionTables {
	t.Helper()
	a := DecisionTable{
		Operator:  "sales.a",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			numberInput("amount"),
			numberInput("band"),
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "2")}}, Answer: "10"},
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "2", "99999")}}, Answer: "20"},
		},
		After: []DecisionFeed{{Operator: "sales.b", Takes: "band"}},
	}
	b := DecisionTable{
		Operator:  "sales.b",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			numberInput("amount"),
			numberInput("band"),
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "2")}}, Answer: "100"},
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "2", "99999")}}, Answer: "200"},
		},
		After: []DecisionFeed{{Operator: "sales.a", Takes: "band"}},
	}
	return DecisionTables{a, b}
}

// The caller's placeholder for band must not answer either decision: the cycle
// is undecided for a, naming band as unread.
func TestOrderedCycleDoesNotAnswerFromTheCallersValue(t *testing.T) {
	tables := cycleTables(t)
	record := DecisionRecord{
		"amount": presentNumber(t, "5"),
		"band":   presentNumber(t, "999"),
	}
	inference, err := ApplyOrderedDecision(tables, "sales.a", record, bindingsOfTable(tableOf(t, tables, "sales.a")))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Inference.Outcome, DecisionUndecided; got != want {
		t.Fatalf("a: outcome = %q, want %q: the caller's band=999 must not answer a ring", got, want)
	}
	if len(inference.Inference.Unread) != 1 || inference.Inference.Unread[0] != "band" {
		t.Fatalf("a: unread = %v, want [band]", inference.Inference.Unread)
	}
	if len(inference.Predecessors) != 1 || inference.Predecessors[0].Offered {
		t.Fatalf("a's predecessor offered an answer in a cycle: %+v", inference.Predecessors)
	}
}

// chainTables is three deep: final reads band from mid, mid reads band from
// rate, rate reads amount alone. Each answer feeds the next input through its
// own order.
func chainTables(t *testing.T) DecisionTables {
	t.Helper()
	rate := DecisionTable{
		Operator:  "sales.rate",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs:    []DecisionInput{numberInput("amount")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")}}, Answer: "1"},
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "10", "99999")}}, Answer: "2"},
		},
	}
	mid := DecisionTable{
		Operator:  "sales.mid",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			numberInput("amount"),
			numberInput("band"),
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "2")}}, Answer: "10"},
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "2", "99999")}}, Answer: "20"},
		},
		After: []DecisionFeed{{Operator: "sales.rate", Takes: "band"}},
	}
	final := DecisionTable{
		Operator:  "sales.final",
		HitPolicy: DecisionHitPolicyUnique,
		Inputs: []DecisionInput{
			numberInput("amount"),
			numberInput("band"),
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "15")}}, Answer: "100"},
			{Conditions: []DecisionCellValue{openEndedRange(t), {Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "15", "99999")}}, Answer: "200"},
		},
		After: []DecisionFeed{{Operator: "sales.mid", Takes: "band"}},
	}
	return DecisionTables{rate, mid, final}
}

// A chain three deep feeds through: rate answers 1, mid turns band 1 into 10,
// and final turns band 10 into 100. The caller's band=999 would have answered
// mid from the caller's value (20) and final from that (200) -- a different
// answer, from a value no table says comes from the record.
func TestOrderedNestedChainFeedsThroughItsOwnOrder(t *testing.T) {
	tables := chainTables(t)
	record := DecisionRecord{
		"amount": presentNumber(t, "5"),
		"band":   presentNumber(t, "999"),
	}
	inference, err := ApplyOrderedDecision(tables, "sales.final", record, bindingsOfTable(tableOf(t, tables, "sales.final")))
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("final: outcome = %q, want %q", got, want)
	}
	if got, want := inference.Inference.Answer, "100"; got != want {
		t.Fatalf("final: answer = %q, want %q (rate 1 -> mid 10 -> final 100); 200 would mean the caller's band=999 leaked", got, want)
	}
}
