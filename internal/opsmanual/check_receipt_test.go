package opsmanual

import (
	"testing"
)

// TestCompareTreatsTheReceiptJournalProcedureAsOperationsFoundation fixes the
// cross-product reading of the receipt journal's own operations procedure: the
// receipt table is deployment infrastructure, not a business declaration, so
// the manual declares no application, its steps surface as specification
// discovery candidates rather than declared TEI subjects, and nothing is
// generated from them. The procedure mirrors
// plan/design/MULTI_LEVEL_SAVE_INPUT_DESIGN_2026-12.md §10 (branch
// feat/multi-level-save-rows).
func TestCompareTreatsTheReceiptJournalProcedureAsOperationsFoundation(t *testing.T) {
	reading, err := Read("../../testdata/operations-manual/receipt-journal", DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 1 || len(reading.Manuals[0].Steps) != 7 {
		t.Fatalf("reading = %+v", reading.Manuals)
	}
	design, err := DesignFromWorkspace(referenceSpace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, design)

	want := []string{"manual-to-design|manual-without-application|receipt-journal-operations"}
	if got := checkKeys(report.Checks); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("checks = %v, want %v", got, want)
	}
	if len(report.Candidates) != 7 {
		t.Fatalf("candidates = %+v", report.Candidates)
	}
	for _, candidate := range report.Candidates {
		if candidate.Kind != CandidateUndesignedAction {
			t.Fatalf("candidate kind = %q, want %q", candidate.Kind, CandidateUndesignedAction)
		}
	}
	if len(report.GeneratedScenarios) != 0 {
		t.Fatalf("generated scenarios = %+v", report.GeneratedScenarios)
	}
	if len(report.NotGenerated) != 7 {
		t.Fatalf("notGenerated = %+v", report.NotGenerated)
	}

	// The D13 inspection record (plan/design/OPERATION_MANUAL_AS_KNOWLEDGE_ASSET_2026-12.md
	// §5.1) is keyed by candidate ID and pinned to a manual revision, and the
	// design says those IDs are stable. That stability is what makes the record
	// reproducible, so it is pinned here rather than assumed: each of the six
	// operations-foundation steps keeps its own ID, and every candidate carries
	// the manual·procedure·step basis the record cites.
	wantIDs := []string{
		"candidate-action-receipt-journal-operations-run-ddl",
		"candidate-action-receipt-journal-operations-name-table",
		"candidate-action-receipt-journal-operations-lookup-before-resend",
		"candidate-action-receipt-journal-operations-keep-one-row-per-operation",
		"candidate-action-receipt-journal-operations-read-effect-unknown",
		"candidate-action-receipt-journal-operations-confirm-by-lookup",
		"candidate-action-receipt-journal-operations-found-false-is-unknown",
	}
	seen := map[string]bool{}
	for _, candidate := range report.Candidates {
		seen[candidate.ID] = true
		if candidate.ManualID != "receipt-journal-operations" {
			t.Fatalf("candidate %s names manual %q", candidate.ID, candidate.ManualID)
		}
		if candidate.Procedure == "" || candidate.StepID == "" || candidate.Subject == "" {
			t.Fatalf("candidate %s lacks the manual·procedure·step basis the D13 record cites: %+v", candidate.ID, candidate)
		}
	}
	for _, id := range wantIDs {
		if !seen[id] {
			t.Fatalf("candidate ID %q is gone; the D13 inspection record cites it, so the ID is not stable", id)
		}
	}
	if len(report.Candidates) != len(wantIDs) {
		t.Fatalf("candidates = %d, want exactly the %d IDs the D13 record cites", len(report.Candidates), len(wantIDs))
	}
}
