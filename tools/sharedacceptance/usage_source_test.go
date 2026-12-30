package sharedacceptance

import (
	"path/filepath"
	"testing"
)

// A decision table only uses the rules it names, so a new candidate may not
// offer it as their source; re-reading recorded evidence is unchanged (#2482).
func TestNewCandidateRefusesAUsageOnlySource(t *testing.T) {
	s, err := takeSnapshot(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	evidence := func(source string) []Evidence {
		return []Evidence{{SubjectKind: "semantic-validation", Subject: "governance.exception.approved_on_is_stated", Source: source}}
	}
	table := evidence("semantic/governance/exception-coverage.tei.md")
	if got := usageOnlySources(s, table); len(got) != 1 || got[0].Code != "EVIDENCE_SUBJECT_SOURCE_MISMATCH" {
		t.Errorf("table as source: %+v", got)
	}
	if got := validateEvidence(s, table); len(got) != 0 {
		t.Errorf("re-reading recorded evidence changed: %+v", got)
	}
	if got := usageOnlySources(s, evidence("semantic/governance/governance-rules.tei.md")); len(got) != 0 {
		t.Errorf("definition as source: %+v", got)
	}
	got := resolveCandidate(s, Candidate{Evidence: table})
	found := false
	for _, d := range got {
		found = found || d.Code == "EVIDENCE_SUBJECT_SOURCE_MISMATCH"
	}
	if !found {
		t.Errorf("the candidate path did not refuse it: %+v", got)
	}
}
