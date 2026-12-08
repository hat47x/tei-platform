package threeelement

import (
	"strings"
	"testing"
)

// This file pins the review aggregation against expected values written here by
// hand from the meaning of each answer set, not read back from AggregateReviews.

// mergeWithConflicts builds a merge result whose conflicted identities are the
// ones named, so a review test does not have to build models.
func mergeWithConflicts(kinds ...struct {
	category string
	id       string
	kind     string
}) MergeResult {
	result := MergeResult{
		SchemaVersion: "tei.three-element.merge/v0",
		Status:        MergeStatusConflicted,
	}
	for _, k := range kinds {
		result.Conflicts = append(result.Conflicts, MergeConflict{
			Category: k.category, ID: k.id, Kind: k.kind,
		})
	}
	return result
}

func conflictTarget(category, id, kind string) struct {
	category string
	id       string
	kind     string
} {
	return struct {
		category string
		id       string
		kind     string
	}{category, id, kind}
}

// identityReviewFor returns the aggregated view of one identity.
func identityReviewFor(t *testing.T, aggregation ReviewAggregation, category, id string) IdentityReview {
	t.Helper()
	for _, identity := range aggregation.Identities {
		if identity.Category == category && identity.ID == id {
			return identity
		}
	}
	t.Fatalf("no aggregated identity for %s/%s: %+v", category, id, aggregation.Identities)
	return IdentityReview{}
}

// Two reviewers choosing the same side is unanimous, and the chosen value names
// that side. It is still a proposal, not a decision.
func TestAggregationReportsUnanimousAnswers(t *testing.T) {
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	reviews := []MergeReview{
		{Reviewer: "human-a", Role: "reviewer", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepOurs}}},
		{Reviewer: "ai-b", Role: "independent-reviewer", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepOurs}}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	// The response version is part of the contract a consumer branches on, so it
	// is pinned here rather than only in the CLI envelope.
	if aggregation.SchemaVersion != "tei.three-element.review-aggregation/v0" {
		t.Fatalf("schemaVersion = %q, want tei.three-element.review-aggregation/v0", aggregation.SchemaVersion)
	}
	identity := identityReviewFor(t, aggregation, DiffCategoryData, "order")
	if identity.Consensus != ReviewConsensusKeepOurs {
		t.Fatalf("consensus = %q, want %q", identity.Consensus, ReviewConsensusKeepOurs)
	}
	if identity.Chosen != ReviewChoiceKeepOurs {
		t.Fatalf("chosen = %q, want %q", identity.Chosen, ReviewChoiceKeepOurs)
	}
	if len(identity.AnsweredBy) != 2 || identity.AnsweredBy[0] != "ai-b" || identity.AnsweredBy[1] != "human-a" {
		t.Fatalf("answeredBy = %v, want both reviewers sorted", identity.AnsweredBy)
	}
	limits := strings.Join(aggregation.AuthorityLimits, "\n")
	for _, need := range []string{
		"aggregation-does-not-resolve-a-conflict",
		"unanimous-answers-are-a-proposal-not-an-acceptance",
		"aggregation-does-not-accept-owner-meaning",
	} {
		if !strings.Contains(limits, need) {
			t.Errorf("the aggregation does not state %q", need)
		}
	}
}

// Different answers are a split, and no value is chosen.
func TestAggregationReportsASplitWithoutChoosing(t *testing.T) {
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	reviews := []MergeReview{
		{Reviewer: "human-a", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepOurs}}},
		{Reviewer: "ai-b", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepTheirs}}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	identity := identityReviewFor(t, aggregation, DiffCategoryData, "order")
	if identity.Consensus != ReviewConsensusSplit {
		t.Fatalf("consensus = %q, want split", identity.Consensus)
	}
	if identity.Chosen != "" {
		t.Fatalf("a split named a chosen value %q", identity.Chosen)
	}
	if len(identity.Split) != 2 {
		t.Fatalf("split = %v, want both choices", identity.Split)
	}
}

// A conflict no reviewer answered is unreviewed. It must not read as agreement
// with either side.
func TestAggregationReportsUnreviewedAsUnreviewed(t *testing.T) {
	merge := mergeWithConflicts(
		conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify),
		conflictTarget(DiffCategoryFunction, "submit", MergeConflictDeleteModify),
	)
	reviews := []MergeReview{
		{Reviewer: "human-a", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceOmit}}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	if got := identityReviewFor(t, aggregation, DiffCategoryData, "order").Consensus; got != ReviewConsensusOmit {
		t.Fatalf("order consensus = %q, want %q", got, ReviewConsensusOmit)
	}
	unreviewed := identityReviewFor(t, aggregation, DiffCategoryFunction, "submit")
	if unreviewed.Consensus != ReviewConsensusUnreviewed {
		t.Fatalf("submit consensus = %q, want %q", unreviewed.Consensus, ReviewConsensusUnreviewed)
	}
	if unreviewed.Chosen != "" {
		t.Fatalf("an unreviewed identity named a chosen value %q", unreviewed.Chosen)
	}
}

// Choosing and deferring are not the same answer: one reviewer choosing while
// another defers is a split, not unanimity.
func TestAggregationDoesNotTreatADeferralAsAgreement(t *testing.T) {
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	reviews := []MergeReview{
		{Reviewer: "human-a", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepOurs}}},
		{Reviewer: "ai-b", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceDefer}}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	identity := identityReviewFor(t, aggregation, DiffCategoryData, "order")
	if identity.Consensus != ReviewConsensusSplit {
		t.Fatalf("consensus = %q, want split", identity.Consensus)
	}
	if identity.Chosen != "" {
		t.Fatalf("a deferral was folded into a choice: %q", identity.Chosen)
	}
	if len(identity.DeferredBy) != 1 || identity.DeferredBy[0] != "ai-b" {
		t.Fatalf("deferredBy = %v, want [ai-b]", identity.DeferredBy)
	}
}

// Every reviewer deferring is `deferred`, which is not the same as unreviewed.
func TestAggregationDistinguishesDeferredFromUnreviewed(t *testing.T) {
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	reviews := []MergeReview{
		{Reviewer: "human-a", Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceDefer}}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	if got := identityReviewFor(t, aggregation, DiffCategoryData, "order").Consensus; got != ReviewConsensusDeferred {
		t.Fatalf("consensus = %q, want deferred", got)
	}
}

// A decision about an identity the merge did not leave in conflict is reported
// as extra, so a reviewer looking at a different proposal is visible.
func TestAggregationReportsExtraDecisions(t *testing.T) {
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	reviews := []MergeReview{
		{Reviewer: "human-a", Decisions: []ReviewDecision{
			{Category: DiffCategoryData, ID: "order", Choice: ReviewChoiceKeepOurs},
			{Category: DiffCategoryData, ID: "not-in-conflict", Choice: ReviewChoiceOmit},
		}},
	}
	aggregation, err := AggregateReviews(merge, reviews)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	if len(aggregation.ExtraDecisions) != 1 {
		t.Fatalf("extraDecisions = %+v, want one", aggregation.ExtraDecisions)
	}
	extra := aggregation.ExtraDecisions[0]
	if extra.ID != "not-in-conflict" || extra.Reviewer != "human-a" {
		t.Fatalf("extra decision = %+v", extra)
	}
}

// A merge with no conflicted identity has nothing to review; saying so is not
// the same as saying every reviewer agreed.
func TestAggregationReportsAMergeWithNothingToReview(t *testing.T) {
	merge := MergeResult{SchemaVersion: "tei.three-element.merge/v0", Status: MergeStatusClean}
	aggregation, err := AggregateReviews(merge, nil)
	if err != nil {
		t.Fatalf("AggregateReviews: %v", err)
	}
	if len(aggregation.Identities) != 0 {
		t.Fatalf("identities = %+v, want none", aggregation.Identities)
	}
	if len(aggregation.Unresolved) == 0 {
		t.Fatal("a merge with no conflicts was not reported as having nothing to review")
	}
}

// An aggregation with no merge has no subject, and a duplicate reviewer name
// cannot be attributed.
func TestAggregationRefusesBadInputs(t *testing.T) {
	if _, err := AggregateReviews(MergeResult{}, nil); err == nil {
		t.Fatal("a merge with no schema version was accepted")
	}
	merge := mergeWithConflicts(conflictTarget(DiffCategoryData, "order", MergeConflictModifyModify))
	if _, err := AggregateReviews(merge, []MergeReview{{Reviewer: "  "}}); err == nil {
		t.Fatal("a review with no reviewer was accepted")
	}
	if _, err := AggregateReviews(merge, []MergeReview{{Reviewer: "a"}, {Reviewer: "a"}}); err == nil {
		t.Fatal("a duplicate reviewer name was accepted")
	}
	if _, err := AggregateReviews(merge, []MergeReview{{
		Reviewer:  "a",
		Decisions: []ReviewDecision{{Category: DiffCategoryData, ID: "order", Choice: "pick-a-side"}},
	}}); err == nil {
		t.Fatal("an unknown choice was accepted")
	}
}

// The vocabularies are closed sets a consumer can branch on.
func TestReviewVocabulariesAreClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
		set   map[string]struct{}
	}{
		{"ReviewChoiceKeepOurs", ReviewChoiceKeepOurs, reviewChoices},
		{"ReviewChoiceKeepTheirs", ReviewChoiceKeepTheirs, reviewChoices},
		{"ReviewChoiceOmit", ReviewChoiceOmit, reviewChoices},
		{"ReviewChoiceDefer", ReviewChoiceDefer, reviewChoices},
		{"ReviewConsensusKeepOurs", ReviewConsensusKeepOurs, reviewConsensusValues},
		{"ReviewConsensusKeepTheirs", ReviewConsensusKeepTheirs, reviewConsensusValues},
		{"ReviewConsensusOmit", ReviewConsensusOmit, reviewConsensusValues},
		{"ReviewConsensusDeferred", ReviewConsensusDeferred, reviewConsensusValues},
		{"ReviewConsensusSplit", ReviewConsensusSplit, reviewConsensusValues},
		{"ReviewConsensusUnreviewed", ReviewConsensusUnreviewed, reviewConsensusValues},
	} {
		if tc.value == "" {
			t.Fatalf("%s is empty", tc.name)
		}
		if _, ok := tc.set[tc.value]; !ok {
			t.Fatalf("%s (%q) is not in its published set", tc.name, tc.value)
		}
	}
	if len(ReviewChoices()) != 4 {
		t.Fatalf("ReviewChoices() = %v, want four values", ReviewChoices())
	}
	if len(ReviewConsensuses()) != 6 {
		t.Fatalf("ReviewConsensuses() = %v, want six values", ReviewConsensuses())
	}
}
