package decisiontable

import (
	"testing"

	"tei/internal/core"
)

// The shared evaluator is the one the real-database read uses (see
// internal/driver/validationread/decision.go), so a hit policy readable in the
// source must be decidable here too. `first` was added to the Workspace's
// evaluator first (plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md
// §71); this file pins its meaning in the shared package, because a read over
// real rows goes through this one.

// firstPolicyTable is two rows that a single value can both satisfy, under
// `first`. The earlier row answers.
func firstPolicyTable(t *testing.T) DecisionTable {
	t.Helper()
	return DecisionTable{
		Operator:  core.CanonicalID("decision-shipping-band"),
		HitPolicy: DecisionHitPolicyFirst,
		Inputs:    []DecisionInput{numberInput("weight")},
		Rows: []DecisionTableRow{
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "0", "10")}}, Answer: "light"},
			{Conditions: []DecisionCellValue{{Kind: DecisionCellNumberRange, RangeValue: closedRange(t, "5", "20")}}, Answer: "heavy"},
		},
	}
}

// "first: the earliest row in table order that applies is the answer"
//
// The value 8 is in both ranges, so both rows apply; under first the earlier
// row answers "light", and the later row is still reported as applying.
func TestApplyDecisionTableFirstTakesTheEarlierRow(t *testing.T) {
	table := firstPolicyTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "8")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Outcome, DecisionMatched; got != want {
		t.Fatalf("outcome = %q, want %q", got, want)
	}
	if inference.Row != 1 || inference.Answer != "light" {
		t.Fatalf("answered row %d as %q, want row 1 as \"light\"", inference.Row, inference.Answer)
	}
	// Both applying rows are reported, so a reader sees the answer depended on
	// the order.
	if len(inference.Rows) != 2 || inference.Rows[0] != 1 || inference.Rows[1] != 2 {
		t.Fatalf("rows = %v, want [1 2]", inference.Rows)
	}
}

// Under unique the same record is a conflict: the table claims exactly one row,
// and the order is not a priority. The policy, not the record, is what differs.
func TestApplyDecisionTableUniqueStillReportsConflict(t *testing.T) {
	table := firstPolicyTable(t)
	table.HitPolicy = DecisionHitPolicyUnique
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "8")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got, want := inference.Outcome, DecisionConflict; got != want {
		t.Fatalf("outcome = %q, want %q under unique", got, want)
	}
}

// Outside the overlap only one row applies, so the two policies answer the
// same: first changes nothing when the table is unambiguous.
func TestApplyDecisionTableFirstOutsideTheOverlapMatchesTheOneRow(t *testing.T) {
	table := firstPolicyTable(t)
	inference, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "2")})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if inference.Row != 1 || inference.Answer != "light" || len(inference.Rows) != 1 {
		t.Fatalf("answered row %d (%v) as %q, want row 1 alone as \"light\"", inference.Row, inference.Rows, inference.Answer)
	}
}

// The batch path decides the same way: a batch is the same question asked
// many times, so a first-policy table answers each record the same as one.
func TestApplyDecisionTableToRecordsFirstTakesTheEarlierRow(t *testing.T) {
	table := firstPolicyTable(t)
	batch, err := ApplyDecisionTableToRecords(table, []DecisionRecord{
		{"weight": presentNumber(t, "8")},
		{"weight": presentNumber(t, "2")},
	})
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	// The counts say why: two matched, and no conflict, because first selects
	// the earlier row instead of refusing.
	counts := batch.Counts()
	if counts.Matched != 2 || counts.Conflict != 0 {
		t.Fatalf("counts = %+v, want 2 matched and 0 conflict", counts)
	}
	if batch.Records[0].Inference.Row != 1 || batch.Records[0].Inference.Answer != "light" {
		t.Fatalf("record 0 answered row %d as %q, want row 1 as \"light\"",
			batch.Records[0].Inference.Row, batch.Records[0].Inference.Answer)
	}
}

// A policy neither the syntax nor this evaluator reads is still refused rather
// than guessed.
func TestApplyDecisionTableRefusesAPolicyItDoesNotDecide(t *testing.T) {
	table := firstPolicyTable(t)
	table.HitPolicy = DecisionHitPolicy("collect")
	if _, err := ApplyDecisionTable(table, DecisionRecord{"weight": presentNumber(t, "8")}); err == nil {
		t.Fatalf("apply succeeded for the hit policy collect; want a refusal")
	}
}
