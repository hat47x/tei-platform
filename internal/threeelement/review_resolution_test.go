package threeelement

import (
	"strings"
	"testing"
)

// This file pins the review resolution against expected values written here by
// hand: which identities the unanimous reviews settle, which stay open, and
// what the resolved proposal contains.
//
// The rule being fixed: a unanimous review closes its conflict, and nothing
// else does. A split, a deferral and an unanswered conflict stay open, and an
// identity whose side declares it twice is not applied at all.

func resolutionFixture(name string, data ...DataElement) ThreeElementModel {
	return mergeFixture(withData(data...))
}

// resolutionScenario builds a merge with one conflicted identity and returns
// the two sides with it.
func resolutionScenario(t *testing.T) (MergeResult, ThreeElementModel, ThreeElementModel) {
	t.Helper()
	base := resolutionFixture("base", dataElement("order", "Order"))
	ours := resolutionFixture("base", dataElement("order", "Order (ours)"))
	theirs := resolutionFixture("base", dataElement("order", "Order (theirs)"))
	merge := MergeModels(base, ours, theirs)
	if merge.Status != MergeStatusConflicted || len(merge.Conflicts) != 1 {
		t.Fatalf("the fixture does not conflict: %+v", merge)
	}
	return merge, ours, theirs
}

// reviewFor builds one reviewer's answer for the conflicted identity.
func reviewFor(reviewer, choice string) MergeReview {
	return MergeReview{
		Reviewer: reviewer,
		Decisions: []ReviewDecision{{
			Category: DiffCategoryData, ID: "order", Choice: choice,
		}},
	}
}

// A unanimous answer for our side is applied, and the resolved model carries
// that side's declaration.
func TestResolveReviewsAppliesAUnanimousAnswer(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewFor("human", ReviewChoiceKeepOurs),
		reviewFor("ai", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 1 {
		t.Fatalf("applied = %+v, want one identity", resolution.Applied)
	}
	if resolution.Applied[0].Choice != ReviewChoiceKeepOurs {
		t.Errorf("choice = %q, want %q", resolution.Applied[0].Choice, ReviewChoiceKeepOurs)
	}
	if len(resolution.Unresolved) != 0 {
		t.Errorf("unresolved = %+v, want none", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 1 {
		t.Fatalf("the resolved model has %d Data elements, want 1", len(resolution.Resolved.DataElements))
	}
	if resolution.Resolved.DataElements[0].Name != "Order (ours)" {
		t.Errorf("the resolved model carries %q, want our side's declaration",
			resolution.Resolved.DataElements[0].Name)
	}
}

// The resolution names the schema it is written as, so a consumer can tell a
// review-resolution payload from the aggregation it was derived from.
func TestResolveReviewsNamesItsSchemaVersion(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewFor("human", ReviewChoiceKeepOurs),
		reviewFor("ai", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	const want = "tei.three-element.review-resolution/v0"
	if resolution.SchemaVersion != want {
		t.Fatalf("schemaVersion = %q, want %q", resolution.SchemaVersion, want)
	}
}

// The same rule with their side: the applied value is that side's declaration,
// taken from that side's model.
func TestResolveReviewsAppliesTheOtherSideWhenThatIsWhatWasAgreed(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewFor("human", ReviewChoiceKeepTheirs),
		reviewFor("ai", ReviewChoiceKeepTheirs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 1 || resolution.Applied[0].Choice != ReviewChoiceKeepTheirs {
		t.Fatalf("applied = %+v, want one keep-theirs", resolution.Applied)
	}
	if resolution.Resolved.DataElements[0].Name != "Order (theirs)" {
		t.Errorf("the resolved model carries %q, want their side's declaration",
			resolution.Resolved.DataElements[0].Name)
	}
}

// Agreeing to leave the identity out closes the conflict without adding it.
func TestResolveReviewsRecordsAnAgreedOmission(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewFor("human", ReviewChoiceOmit),
		reviewFor("ai", ReviewChoiceOmit),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 1 || resolution.Applied[0].Choice != ReviewChoiceOmit {
		t.Fatalf("applied = %+v, want one omit", resolution.Applied)
	}
	if len(resolution.Unresolved) != 0 {
		t.Errorf("unresolved = %+v, want none", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 0 {
		t.Errorf("the omitted identity is present in the resolved model: %+v", resolution.Resolved.DataElements)
	}
}

// A split, a deferral and an unanswered conflict all stay open, and the reason
// says which one it was.
func TestResolveReviewsLeavesOpenWhatWasNotSettled(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	for _, tc := range []struct {
		name       string
		reviews    []MergeReview
		wantReason string
	}{{"split", []MergeReview{
		reviewFor("human", ReviewChoiceKeepOurs),
		reviewFor("ai", ReviewChoiceKeepTheirs),
	}, ReviewResolutionReasonSplit},
		{"deferred", []MergeReview{
			reviewFor("human", ReviewChoiceDefer),
			reviewFor("ai", ReviewChoiceDefer),
		}, ReviewResolutionReasonDeferred},
		{"unreviewed", nil, ReviewResolutionReasonUnreviewed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			aggregation, err := AggregateReviews(merge, tc.reviews)
			if err != nil {
				t.Fatalf("aggregate: %v", err)
			}
			resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
			if err != nil {
				t.Fatalf("resolve: %v", err)
			}
			if len(resolution.Applied) != 0 {
				t.Errorf("applied = %+v, want none", resolution.Applied)
			}
			if len(resolution.Unresolved) != 1 {
				t.Fatalf("unresolved = %+v, want one identity", resolution.Unresolved)
			}
			if resolution.Unresolved[0].Reason != tc.wantReason {
				t.Errorf("reason = %q, want %q", resolution.Unresolved[0].Reason, tc.wantReason)
			}
			if len(resolution.Resolved.DataElements) != 0 {
				t.Errorf("an open identity is present in the resolved model: %+v", resolution.Resolved.DataElements)
			}
		})
	}
}

// An identity the chosen side declares twice is not applied: the change could
// not be attributed to one declaration, so applying either would be a guess.
func TestResolveReviewsDoesNotApplyAnAmbiguousDeclaration(t *testing.T) {
	merge, _, theirs := resolutionScenario(t)
	ambiguous := resolutionFixture("base",
		dataElement("order", "Order (ours)"),
		dataElement("order", "Order (ours, second declaration)"),
	)
	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewFor("human", ReviewChoiceKeepOurs),
		reviewFor("ai", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	resolution, err := ResolveReviews(merge, ambiguous, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 0 {
		t.Errorf("applied = %+v, want none: the side declares it twice", resolution.Applied)
	}
	if len(resolution.Unresolved) != 1 ||
		resolution.Unresolved[0].Reason != ReviewResolutionReasonAmbiguous {
		t.Fatalf("unresolved = %+v, want one ambiguous identity", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 0 {
		t.Errorf("the ambiguous identity is present in the resolved model: %+v", resolution.Resolved.DataElements)
	}
}

// An aggregation that says nothing about a conflicted identity leaves it open.
// The aggregation is not allowed to close a conflict nobody covered.
func TestResolveReviewsLeavesOpenWhatTheAggregationDoesNotCover(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	// Drop the identity from the aggregation, as if it had never been covered.
	aggregation.Identities = nil

	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 0 {
		t.Errorf("applied = %+v, want none", resolution.Applied)
	}
	if len(resolution.Unresolved) != 1 ||
		resolution.Unresolved[0].Reason != ReviewResolutionReasonNotAggregated {
		t.Fatalf("unresolved = %+v, want one uncovered identity", resolution.Unresolved)
	}
}

// A merge without conflicts has nothing to resolve, and the result says so
// rather than inventing an empty resolution.
func TestResolveReviewsOnAMergeWithoutConflicts(t *testing.T) {
	base := resolutionFixture("base", dataElement("order", "Order"))
	ours := resolutionFixture("base", dataElement("order", "Order (ours)"))
	theirs := resolutionFixture("base", dataElement("order", "Order"))
	merge := MergeModels(base, ours, theirs)
	if merge.Status != MergeStatusClean {
		t.Fatalf("the fixture conflicts: %+v", merge)
	}
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if len(resolution.Applied) != 0 || len(resolution.Unresolved) != 0 {
		t.Errorf("a clean merge reported resolutions: %+v", resolution)
	}
	if len(resolution.Resolved.DataElements) != 1 {
		t.Errorf("the resolved model lost the merged identity: %+v", resolution.Resolved.DataElements)
	}
}

// An aggregation about another merge is refused, and so is a missing one.
func TestResolveReviewsRefusesAnAggregationAboutAnotherMerge(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	aggregation.MergeStatus = MergeStatusClean

	if _, err := ResolveReviews(merge, ours, theirs, aggregation); err == nil {
		t.Fatal("an aggregation about another merge was applied")
	} else if !strings.Contains(err.Error(), "another merge") {
		t.Errorf("the refusal does not say what is wrong: %v", err)
	}

	if _, err := ResolveReviews(merge, ours, theirs, ReviewAggregation{}); err == nil {
		t.Fatal("a missing aggregation was applied")
	}
	if _, err := ResolveReviews(MergeResult{}, ours, theirs, aggregation); err == nil {
		t.Fatal("a missing merge was resolved")
	}
}

// The resolution is a proposal, and it says so.
func TestResolveReviewsStatesItsAuthorityLimits(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	limits := strings.Join(resolution.AuthorityLimits, " ")
	for _, needle := range []string{
		"resolution-applies-unanimous-reviews-only",
		"a-resolved-model-is-a-proposal-not-a-source-write",
		"resolution-does-not-accept-owner-meaning",
	} {
		if !strings.Contains(limits, needle) {
			t.Errorf("the authority limits do not name %q: %v", needle, resolution.AuthorityLimits)
		}
	}
}

// Same structural fingerprint, conflict identity and status do not imply the
// same reviewed declarations. AuthorityLimits are compared by merge but not
// by ModelFingerprint. Keep the public structural fingerprint unchanged.
func TestResolveReviewsBindsTheReviewedDeclarations(t *testing.T) {
	fixture := func(limit string) ThreeElementModel {
		data := dataElement("order", "Order")
		data.AuthorityLimits = []string{limit}
		return resolutionFixture("base", data)
	}
	base, ours, theirs := fixture("observation-only"), fixture("read-only"), fixture("source-only")
	merge := MergeModels(base, ours, theirs)
	if len(merge.Conflicts) != 1 || merge.Conflicts[0].ID != "order" || merge.Status != MergeStatusConflicted {
		t.Fatalf("expected one declaration conflict: %+v", merge)
	}
	aggregation, err := AggregateReviews(merge, []MergeReview{reviewFor("human", ReviewChoiceKeepOurs)})
	if err != nil {
		t.Fatal(err)
	}
	if len(aggregation.Revisions) != 3 {
		t.Fatalf("missing aggregation revisions: %+v", aggregation)
	}
	resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
	if err != nil || len(resolution.Applied) != 1 || len(resolution.Unresolved) != 0 ||
		len(resolution.Resolved.DataElements) != 1 {
		t.Fatalf("same reviewed declarations must resolve: %+v / %v", resolution, err)
	}
	limits := resolution.Resolved.DataElements[0].AuthorityLimits
	if len(limits) != 1 || limits[0] != "read-only" {
		t.Fatalf("unexpected applied declaration: %+v", limits)
	}

	moved := fixture("no-source-writes")
	if ModelFingerprint(moved) != ModelFingerprint(ours) {
		t.Fatal("the structural fingerprint contract changed")
	}
	recomputed := MergeModels(base, moved, theirs)
	if recomputed.Status != merge.Status || len(recomputed.Conflicts) != 1 ||
		recomputed.Conflicts[0].ID != merge.Conflicts[0].ID ||
		recomputed.Conflicts[0].Kind != merge.Conflicts[0].Kind {
		t.Fatalf("the changed declaration must retain the same conflict identity: %+v", recomputed)
	}
	if recomputed.Revisions[1].Fingerprint != merge.Revisions[1].Fingerprint ||
		recomputed.Revisions[1].DeclarationFingerprint == merge.Revisions[1].DeclarationFingerprint {
		t.Fatalf("the review-specific revision did not move: %+v", recomputed.Revisions)
	}
	if _, err := ResolveReviews(recomputed, moved, theirs, aggregation); err == nil {
		t.Fatal("a review of a different authority declaration was applied")
	}

	// A changed cache stamp is not a changed declaration.
	observed := ours
	observed.ModelFingerprint = "stale-stamp"
	observed.Diagnostics = []Diagnostic{{Code: "cached-observation", Severity: SeverityWarning}}
	reobserved := MergeModels(base, observed, theirs)
	if _, err := ResolveReviews(reobserved, observed, theirs, aggregation); err != nil {
		t.Fatalf("cached observations must not invalidate a declaration review: %v", err)
	}
}

func TestResolveReviewsRefusesMissingRevisionBinding(t *testing.T) {
	merge, ours, theirs := resolutionScenario(t)
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	legacy := aggregation
	legacy.Revisions = nil
	if _, err := ResolveReviews(merge, ours, theirs, legacy); err == nil {
		t.Fatal("a legacy aggregation without revisions was accepted")
	}
	// A legacy proposal and its matching legacy aggregation are still not
	// bound to declarations.
	for i := range merge.Revisions {
		merge.Revisions[i].DeclarationFingerprint = ""
	}
	legacy, err = AggregateReviews(merge, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveReviews(merge, ours, theirs, legacy); err == nil {
		t.Fatal("legacy records without declaration fingerprints were accepted")
	}
}

// The reviewed conflict's name and kind remain the same when any of the
// three inputs moves. Each side is checked, not just the selected side.
func TestResolveReviewsRefusesChangedInputRevisions(t *testing.T) {
	fixture := func(name string) ThreeElementModel {
		return resolutionFixture("base", dataElement("order", name))
	}
	base, ours, theirs := fixture("Order"), fixture("Ours order"), fixture("Theirs order")
	merge := MergeModels(base, ours, theirs)
	aggregation, err := AggregateReviews(merge, []MergeReview{reviewFor("human", ReviewChoiceKeepOurs)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		side               string
		base, ours, theirs ThreeElementModel
	}{
		{"base", fixture("Other base"), ours, theirs},
		{"ours", base, fixture("Other ours"), theirs},
		{"theirs", base, ours, fixture("Other theirs")},
	} {
		t.Run(tc.side, func(t *testing.T) {
			moved := MergeModels(tc.base, tc.ours, tc.theirs)
			if len(moved.Conflicts) != 1 || moved.Status != merge.Status ||
				moved.Conflicts[0].ID != merge.Conflicts[0].ID ||
				moved.Conflicts[0].Kind != merge.Conflicts[0].Kind {
				t.Fatalf("expected the same conflict identity and kind: %+v", moved)
			}
			if _, err := ResolveReviews(moved, tc.ours, tc.theirs, aggregation); err == nil {
				t.Fatalf("a review of another %s revision was accepted", tc.side)
			}
		})
	}
}
