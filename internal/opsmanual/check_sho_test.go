package opsmanual

import (
	"testing"
)

// TestCompareTreatsAnSHOProcedureAsPractice fixes the cross-product reading of
// the SHO authoring walkthrough: SHO's steps are operation practice TEI does
// not model, so they become specification-discovery candidates and are not
// silently checked as declared TEI subjects or generated as scenario steps.
func TestCompareTreatsAnSHOProcedureAsPractice(t *testing.T) {
	reading, err := Read("../../testdata/operations-manual/sho-walkthrough", DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(reading.Manuals) != 1 || len(reading.Manuals[0].Steps) != 8 {
		t.Fatalf("reading = %+v", reading.Manuals)
	}
	design, err := DesignFromWorkspace(referenceSpace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	report := Compare(reading, design)

	want := []string{"manual-to-design|manual-without-application|sho-authoring-walkthrough"}
	if got := checkKeys(report.Checks); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("checks = %v, want %v", got, want)
	}
	if len(report.Candidates) != 8 {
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
	if len(report.NotGenerated) != 8 {
		t.Fatalf("notGenerated = %+v", report.NotGenerated)
	}
	for _, entry := range report.NotGenerated {
		if entry.Reason != "manual-application-not-comparable" {
			t.Fatalf("notGenerated reason = %q", entry.Reason)
		}
	}
	if len(report.Diagnostics) != 0 {
		t.Fatalf("diagnostics = %+v", report.Diagnostics)
	}
}
