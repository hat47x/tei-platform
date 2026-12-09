package threeelement

import (
	"sort"
	"testing"
)

// Acceptance criterion 3 of #4134 asks that an incorrect implementation be
// detected without changing the fixed Expected. A mutation run needs a harness the
// repository does not have, so these controls do what the repository's existing
// positive controls do (internal/syntax/rule_authoring_positive_control_test.go):
// they run the *same comparison* the real implementation passes against a
// deliberately wrong projection, and require it to fail with the specific
// obligation the mutant lost or invented.
//
// This does not measure a mutation score. It shows that the fixture's comparison
// discriminates: each mutant below is a plausible mistake, not a random edit, and
// the control names the row it changes.

// mutateObligations returns the fixture's real projection with one deliberate
// defect applied. Keeping the whole slice (rather than hand-writing a list) means
// a control can only be satisfied by the projection the real implementation
// produces, plus the named defect.
func realFixtureObligations(t *testing.T) (ThreeElementModel, fixtureExpected, []Obligation) {
	t.Helper()
	model, expected := loadObligationFixture(t)
	report := DiscoverObligations(model)
	if len(report.Obligations) == 0 {
		t.Fatalf("the fixture produced no obligations, so no control has a subject")
	}
	return model, expected, report.Obligations
}

// dropKind removes every obligation of one kind.
func dropKind(obligations []Obligation, kind string) []Obligation {
	var out []Obligation
	for _, obligation := range obligations {
		if obligation.Kind != kind {
			out = append(out, obligation)
		}
	}
	return out
}

// replaceStatus rewrites the status of every obligation of one kind.
func replaceStatus(obligations []Obligation, kind, status string) []Obligation {
	out := append([]Obligation(nil), obligations...)
	for i := range out {
		if out[i].Kind == kind {
			out[i].Status = status
		}
	}
	return out
}

// dropDetail removes every obligation whose Detail names one attribute.
func dropDetail(obligations []Obligation, detail string) []Obligation {
	var out []Obligation
	for _, obligation := range obligations {
		if obligation.Detail != detail {
			out = append(out, obligation)
		}
	}
	return out
}

// inventKeyObligation adds a uniqueness obligation for a Data element that
// declares no key. This is the "invent a constraint the model does not state"
// mistake the projection is supposed to avoid.
func inventKeyObligation(obligations []Obligation) []Obligation {
	out := append([]Obligation(nil), obligations...)
	out = append(out, Obligation{
		Kind: ObligationKeyUnique, Status: ObligationNeedsData,
		SubjectKind: "data", SubjectID: "orphan",
		Claim: "rows of orphan are unique on note", Source: "invented",
		Detail: "note",
	})
	return out
}

// Each plausible defect is caught, and the control names the row it changed. The
// expectation is not amended for any of them: a mutant that needed a new Expected
// would not be a detection.
func TestObligationFixtureDetectsPlausibleMutants(t *testing.T) {
	_, expected, real := realFixtureObligations(t)

	// The real implementation passes the comparison; without this the controls
	// below would prove nothing.
	if diff := obligationDiff(real, expected.Obligations); len(diff) > 0 {
		t.Fatalf("the real projection already disagrees with the expectation: %v", diff)
	}

	cases := []struct {
		name string
		// mutant is the wrong projection the control feeds to the comparison.
		mutant []Obligation
		// wantDiff is a substring that must appear in the reported difference, so
		// the control says *which* obligation the defect changed, not merely that
		// something did.
		wantDiff string
	}{
		{
			name:     "M-1 a uniqueness check is never derived",
			mutant:   dropKind(real, ObligationKeyUnique),
			wantDiff: "only-expected:declared-key-is-unique",
		},
		{
			name:     "M-2 a presence check is never derived",
			mutant:   dropKind(real, ObligationKeyPresent),
			wantDiff: "only-expected:declared-key-is-present",
		},
		{
			name:     "M-3 a resolvable relation is reported as blocked",
			mutant:   replaceStatus(real, ObligationRelationResolves, ObligationBlocked),
			wantDiff: "only-expected:declared-relation-resolves|stated",
		},
		{
			name:     "M-4 a row-level check is claimed settled by the model alone",
			mutant:   replaceStatus(real, ObligationKeyUnique, ObligationStated),
			wantDiff: "only-expected:declared-key-is-unique|needs-data",
		},
		{
			name:     "M-5 the composite key loses one member",
			mutant:   dropDetail(real, "orderId,customerId"),
			wantDiff: "only-expected:declared-key-is-unique|needs-data|data|order|orderId,customerId",
		},
		{
			name:     "M-6 an element with no declared key is given one",
			mutant:   inventKeyObligation(real),
			wantDiff: "only-stated:declared-key-is-unique|needs-data|data|orphan|note",
		},
		{
			name:     "M-7 operations are not resolved at all",
			mutant:   dropKind(real, ObligationOperationResolves),
			wantDiff: "only-expected:declared-operation-resolves",
		},
		{
			name:     "M-8 the manual activity is treated as a missing mapping",
			mutant:   append(append([]Obligation(nil), real...), Obligation{Kind: ObligationActivityResolves, Status: ObligationBlocked, SubjectKind: "business", SubjectID: "desk", Claim: "activity phoneCall names a declared Function", Source: "mutant", Detail: "phoneCall"}),
			wantDiff: "only-stated:declared-activity-function-resolves|blocked|business|desk|phoneCall",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := obligationDiff(tc.mutant, expected.Obligations)
			if len(diff) == 0 {
				t.Fatalf("the mutant was not detected: the comparison accepted %d obligations", len(tc.mutant))
			}
			found := false
			for _, row := range diff {
				if contains(row, tc.wantDiff) {
					found = true
				}
			}
			if !found {
				t.Fatalf("the mutant was detected, but not by the obligation it changed:\nwant a row containing %q\ngot %v",
					tc.wantDiff, diff)
			}
		})
	}
}

// The controls themselves have to be able to fail: an empty mutant slice is
// trivially different, and a mutant equal to the real projection is not. This
// guards against a control whose comparison was accidentally inverted.
func TestObligationMutationControlsAreNotVacuous(t *testing.T) {
	_, expected, real := realFixtureObligations(t)
	if diff := obligationDiff(real, expected.Obligations); len(diff) != 0 {
		t.Fatalf("the unmutated projection is reported as different: %v", diff)
	}
	if diff := obligationDiff(nil, expected.Obligations); len(diff) == 0 {
		t.Fatalf("an empty projection is reported as equal")
	}
	// Every difference the controls rely on must name a row, so the fail messages
	// above stay readable. The earlier version only looped over the differences and
	// rejected an empty one, so if dropKind produced no difference at all the loop ran
	// zero times and the test passed — the guard against vacuity was itself vacuous.
	diff := obligationDiff(dropKind(real, ObligationKeyUnique), expected.Obligations)
	if len(diff) == 0 {
		t.Fatalf("dropping the %s obligations produced no difference, so the controls "+
			"that rely on that mutation cannot distinguish anything", ObligationKeyUnique)
	}
	sort.Strings(diff)
	for _, row := range diff {
		if row == "" {
			t.Fatalf("a difference row is empty")
		}
	}
	// And the fixture really does state obligations of that kind, so the mutation has
	// something to remove rather than being a no-op on this data.
	count := 0
	for _, obligation := range real {
		if obligation.Kind == ObligationKeyUnique {
			count++
		}
	}
	if count == 0 {
		t.Fatalf("the fixture states no %s obligation, so dropKind is a no-op on it",
			ObligationKeyUnique)
	}
}

// contains is a local substring test so this file does not import strings for one
// call.
func contains(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	if len(needle) > len(haystack) {
		return false
	}
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
