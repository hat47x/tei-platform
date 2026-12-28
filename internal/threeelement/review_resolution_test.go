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

func TestResolveReviewsHandlesConflictedHeaderFields(t *testing.T) {
	base, ours, theirs := mergeFixture(), mergeFixture(), mergeFixture()
	base.ModelID, base.Name, base.Description = "base-model", "Base name", "Base description"
	ours.ModelID, ours.Name, ours.Description = "ours-model", "Ours name", "Ours description"
	theirs.ModelID, theirs.Name, theirs.Description = "theirs-model", "Theirs name", "Theirs description"
	merge := MergeModels(base, ours, theirs)
	if merge.Status != MergeStatusConflicted || len(merge.Conflicts) != 3 ||
		merge.Merged.ModelID != "base-model" || merge.Merged.Name != "Base name" || merge.Merged.Description != "Base description" {
		t.Fatalf("unresolved header must retain base: %+v", merge)
	}
	for _, tc := range []struct {
		choice, id, name, description string
		applied, unresolved           int
	}{
		{ReviewChoiceKeepOurs, "ours-model", "Ours name", "Ours description", 3, 0},
		{ReviewChoiceKeepTheirs, "theirs-model", "Theirs name", "Theirs description", 3, 0},
		{ReviewChoiceOmit, "base-model", "Base name", "Base description", 3, 0},
		{ReviewChoiceDefer, "base-model", "Base name", "Base description", 0, 3},
		{"", "base-model", "Base name", "Base description", 0, 3},
	} {
		t.Run(tc.choice, func(t *testing.T) {
			var reviews []MergeReview
			if tc.choice != "" {
				reviews = []MergeReview{{Reviewer: "reviewer", Decisions: []ReviewDecision{
					{Category: DiffCategoryModel, ID: "modelId", Choice: tc.choice},
					{Category: DiffCategoryModel, ID: "name", Choice: tc.choice},
					{Category: DiffCategoryModel, ID: "description", Choice: tc.choice},
				}}}
			}
			aggregation, err := AggregateReviews(merge, reviews)
			if err != nil {
				t.Fatal(err)
			}
			resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
			if err != nil {
				t.Fatal(err)
			}
			if got := resolution.Resolved; got.ModelID != tc.id || got.Name != tc.name || got.Description != tc.description {
				t.Fatalf("resolved header = %+v, want %q / %q / %q", got, tc.id, tc.name, tc.description)
			}
			if len(resolution.Applied) != tc.applied || len(resolution.Unresolved) != tc.unresolved {
				t.Fatalf("applied=%+v unresolved=%+v", resolution.Applied, resolution.Unresolved)
			}
			for _, applied := range resolution.Applied {
				if applied.Category != DiffCategoryModel || applied.Choice != tc.choice {
					t.Fatalf("unexpected applied review: %+v", applied)
				}
			}
		})
	}

	t.Run("mixed-choices", func(t *testing.T) {
		aggregation, err := AggregateReviews(merge, []MergeReview{{Reviewer: "reviewer", Decisions: []ReviewDecision{
			{Category: DiffCategoryModel, ID: "modelId", Choice: ReviewChoiceKeepOurs},
			{Category: DiffCategoryModel, ID: "name", Choice: ReviewChoiceKeepTheirs},
			{Category: DiffCategoryModel, ID: "description", Choice: ReviewChoiceOmit},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		resolution, err := ResolveReviews(merge, ours, theirs, aggregation)
		if err != nil {
			t.Fatal(err)
		}
		if got := resolution.Resolved; got.ModelID != "ours-model" || got.Name != "Theirs name" || got.Description != "Base description" {
			t.Fatalf("mixed header choices resolved to %+v", got)
		}
		if len(resolution.Applied) != 3 || len(resolution.Unresolved) != 0 {
			t.Fatalf("applied=%+v unresolved=%+v", resolution.Applied, resolution.Unresolved)
		}
		want := map[string]string{"modelId": ReviewChoiceKeepOurs, "name": ReviewChoiceKeepTheirs, "description": ReviewChoiceOmit}
		for _, applied := range resolution.Applied {
			if applied.Category != DiffCategoryModel || want[applied.ID] != applied.Choice {
				t.Fatalf("unexpected applied review: %+v", applied)
			}
			delete(want, applied.ID)
		}
		if len(want) != 0 {
			t.Fatalf("missing applied choices: %+v", want)
		}
	})
}
