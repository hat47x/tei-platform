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
	if len(reading.Manuals) != 1 || len(reading.Manuals[0].Steps) != 6 {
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
	if len(report.Candidates) != 6 {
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
	if len(report.NotGenerated) != 6 {
		t.Fatalf("notGenerated = %+v", report.NotGenerated)
	}
}
