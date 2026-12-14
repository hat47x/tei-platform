package workspace

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/syntax"
)

// The batch wrapper used to refuse a `first` table where the shared batch
// answered it: the duplicated evaluator checked only `unique`, so whoever
// connected either form would get a different answer for the same table
// (DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08 §4.3). The wrapper now
// delegates to the shared batch, which accepts both policies -- like the
// single-record form in this package always did. This file pins the wrapper to
// the shared behavior, so the divergence cannot come back silently.
func TestBatchWrapperAnswersAFirstTable(t *testing.T) {
	table := DecisionTable{
		Operator:  "sales.shipping_band",
		File:      "semantic/sales/shipping.tei.md",
		HitPolicy: syntax.DecisionHitPolicyFirst,
		Inputs: []DecisionInput{
			{Name: "weight", Input: semantic.OperatorInputDeclaration{Name: "weight", Type: semantic.OperatorInputNumber}},
		},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "0", "10")}}, Answer: "light"},
			{Conditions: []DecisionCellValue{{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange(t, "5", "20")}}, Answer: "heavy"},
		},
	}
	record := DecisionRecord{
		"weight": DecisionInputValue{State: DecisionValuePresent, Number: conformanceRange(t, "8", "").Lower},
	}
	batch, err := ApplyDecisionTableToRecords(table, []DecisionRecord{record})
	if err != nil {
		t.Fatalf("the batch refused a first table: %v", err)
	}
	if len(batch.Records) != 1 {
		t.Fatalf("records = %d, want 1", len(batch.Records))
	}
	inference := batch.Records[0].Inference
	if inference.Outcome != DecisionMatched {
		t.Fatalf("outcome = %q, want matched", inference.Outcome)
	}
	// Under first the earliest applying row answers: row 1 (light), even though
	// row 2 also applies to weight 8.
	if inference.Row != 1 || inference.Answer != "light" {
		t.Fatalf("row = %d answer = %q, want row 1 \"light\" (the earliest applying row)", inference.Row, inference.Answer)
	}
	if len(inference.Rows) != 2 {
		t.Fatalf("rows = %v, want both applying rows reported", inference.Rows)
	}
}
