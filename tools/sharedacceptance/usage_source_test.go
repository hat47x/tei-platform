package sharedacceptance

import (
	"path/filepath"
	"testing"

	"tei/internal/sourceindex"
)

// A new candidate may offer as a source only a file that declares the subject;
// re-reading recorded evidence is unchanged (#2482).
func TestNewCandidateRefusesASourceThatDoesNotDeclareTheSubject(t *testing.T) {
	s, err := takeSnapshot(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	const rule = "governance.exception.approved_on_is_stated"
	const table = "semantic/governance/exception-coverage.tei.md"
	const rules = "semantic/governance/governance-rules.tei.md"
	var implementation sourceindex.Reference
	for _, ref := range s.index.References {
		if ref.Role == sourceindex.RoleImplementation {
			implementation = ref
			break
		}
	}
	if implementation.Role == "" {
		t.Fatal("the example has no implementation reference")
	}
	typed := func(kind, id, source string) []Evidence {
		return []Evidence{{SubjectKind: kind, Subject: id, Source: source}}
	}
	for name, tc := range map[string]struct {
		evidence []Evidence
		refused  bool
	}{
		"typed usage only":    {typed("semantic-validation", rule, table), true},
		"typed definition":    {typed("semantic-validation", rule, rules), false},
		"untyped usage only":  {typed("", rule, table), true},
		"untyped unrelated":   {typed("", rule, "semantic/governance/operators.tei.md"), true},
		"untyped definition":  {typed("", rule, rules), false},
		"implementation only": {typed(implementation.Subject.Kind, implementation.Subject.ID, implementation.ArtifactPath), true},
	} {
		got := undeclaringSources(s, tc.evidence)
		if (len(got) != 0) != tc.refused {
			t.Errorf("%s: %+v", name, got)
		}
		if reread := validateEvidence(s, tc.evidence); len(reread) != 0 {
			t.Errorf("%s: re-reading recorded evidence changed: %+v", name, reread)
		}
	}
	found := false
	for _, d := range resolveCandidate(s, Candidate{Evidence: typed("", rule, table)}) {
		found = found || d.Code == "EVIDENCE_SUBJECT_SOURCE_MISMATCH"
	}
	if !found {
		t.Error("the candidate path did not refuse an untyped usage-only source")
	}
}
