package threeelement

import (
	"testing"
)

// This file pins the role boundary of the review aggregation: what a reviewer's
// Role string does and does not do.
//
// The design (§6-4) leaves the review-permission vocabulary -- who may answer as
// which role -- to the Owner. Until that decision, the one thing that can be
// pinned objectively is that the aggregation is NOT an authority engine:
//
//   - the consensus a set of answers produces does not depend on the reviewers'
//     Role strings. Two answers that agree agree, whatever their roles claim;
//   - a role that sounds authoritative ("owner") earns no extra weight, and a
//     role that sounds subordinate ("bot") earns no less. An aggregation that
//     changed with the role strings would be grading authority it was never
//     given, which is exactly what the authority limits forbid;
//   - the answered/unanswered distinction follows the choices, not the roles: a
//     review that answers only some identities leaves the others unreviewed even
//     if the reviewer's role sounds authoritative.
//
// The Role string is still recorded on the MergeReview, so a reader of the raw
// review documents sees it; the aggregation just does not act on it.

func roleFixture(t *testing.T) MergeResult {
	t.Helper()
	base := mergeFixture(withData(dataElement("order", "Order")))
	ours := mergeFixture(withData(dataElement("order", "Order (ours)")))
	theirs := mergeFixture(withData(dataElement("order", "Order (theirs)")))
	merge := MergeModels(base, ours, theirs)
	if merge.Status != MergeStatusConflicted || len(merge.Conflicts) != 1 {
		t.Fatalf("the fixture does not conflict: %+v", merge)
	}
	return merge
}

// reviewWithRole builds one reviewer's answer with an arbitrary role string.
func reviewWithRole(reviewer, role, choice string) MergeReview {
	return MergeReview{
		Reviewer: reviewer,
		Role:     role,
		Decisions: []ReviewDecision{{
			Category: DiffCategoryData, ID: "order", Choice: choice,
		}},
	}
}

// The consensus does not depend on the reviewers' Role strings: two answers
// that agree produce the same consensus whatever their roles claim. Swapping
// the roles changes nothing, because the aggregation does not grade authority.
func TestReviewAggregationDoesNotGradeRoles(t *testing.T) {
	merge := roleFixture(t)

	first, err := AggregateReviews(merge, []MergeReview{
		reviewWithRole("human", "owner", ReviewChoiceKeepOurs),
		reviewWithRole("bot", "assistant", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	second, err := AggregateReviews(merge, []MergeReview{
		reviewWithRole("human", "assistant", ReviewChoiceKeepOurs),
		reviewWithRole("bot", "owner", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	third, err := AggregateReviews(merge, []MergeReview{
		reviewWithRole("human", "", ReviewChoiceKeepOurs),
		reviewWithRole("bot", "", ReviewChoiceKeepOurs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}

	if first.Identities[0].Consensus != ReviewConsensusKeepOurs {
		t.Fatalf("consensus = %q, want %q", first.Identities[0].Consensus, ReviewConsensusKeepOurs)
	}
	if second.Identities[0].Consensus != first.Identities[0].Consensus ||
		third.Identities[0].Consensus != first.Identities[0].Consensus {
		t.Fatalf("the consensus changed with the role strings: %q / %q / %q",
			first.Identities[0].Consensus, second.Identities[0].Consensus, third.Identities[0].Consensus)
	}
	// A split is a split whatever the roles say too.
	split, err := AggregateReviews(merge, []MergeReview{
		reviewWithRole("human", "owner", ReviewChoiceKeepOurs),
		reviewWithRole("bot", "assistant", ReviewChoiceKeepTheirs),
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if split.Identities[0].Consensus != ReviewConsensusSplit {
		t.Fatalf("consensus = %q, want %q: an owner's answer does not override the other side",
			split.Identities[0].Consensus, ReviewConsensusSplit)
	}
	if split.Identities[0].Chosen != "" {
		t.Fatalf("a split reported a chosen value: %q", split.Identities[0].Chosen)
	}
}

// The answered/unanswered distinction follows the choices, not the roles: an
// authoritative-sounding reviewer who answers a different identity leaves the
// conflict unreviewed, and the answer is reported as extra rather than applied.
func TestReviewAggregationDoesNotPromoteAnswersByRole(t *testing.T) {
	merge := roleFixture(t)

	aggregation, err := AggregateReviews(merge, []MergeReview{
		{
			Reviewer: "human",
			Role:     "owner",
			Decisions: []ReviewDecision{{
				Category: DiffCategoryData, ID: "some-other-identity", Choice: ReviewChoiceKeepOurs,
			}},
		},
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if len(aggregation.Identities) != 1 {
		t.Fatalf("identities = %d, want 1", len(aggregation.Identities))
	}
	if aggregation.Identities[0].Consensus != ReviewConsensusUnreviewed {
		t.Fatalf("consensus = %q, want %q: an unanswered conflict stays unanswered",
			aggregation.Identities[0].Consensus, ReviewConsensusUnreviewed)
	}
	if aggregation.Identities[0].Chosen != "" {
		t.Fatalf("an unreviewed conflict reported a chosen value: %q", aggregation.Identities[0].Chosen)
	}
	if len(aggregation.ExtraDecisions) != 1 {
		t.Fatalf("extra decisions = %d, want 1: the off-target answer is reported, not applied",
			len(aggregation.ExtraDecisions))
	}
}

// The same neutrality holds through to the resolution: a unanimous answer is
// applied whatever roles the agreeing reviewers claim, and the applied record
// does not turn the role into an authority stamp.
func TestReviewResolutionIsRoleNeutral(t *testing.T) {
	merge := roleFixture(t)
	ours := mergeFixture(withData(dataElement("order", "Order (ours)")))
	theirs := mergeFixture(withData(dataElement("order", "Order (theirs)")))

	aggregation, err := AggregateReviews(merge, []MergeReview{
		reviewWithRole("human", "owner", ReviewChoiceKeepOurs),
		reviewWithRole("bot", "assistant", ReviewChoiceKeepOurs),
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
	if len(resolution.Unresolved) != 0 {
		t.Fatalf("unresolved = %+v, want none", resolution.Unresolved)
	}
	if len(resolution.Resolved.DataElements) != 1 ||
		resolution.Resolved.DataElements[0].Name != "Order (ours)" {
		t.Fatalf("the resolved model carries %+v, want our side's declaration",
			resolution.Resolved.DataElements)
	}
	// The applied record carries the choice and the consensus, not a role.
	if resolution.Applied[0].Consensus != ReviewConsensusKeepOurs {
		t.Fatalf("consensus = %q, want %q", resolution.Applied[0].Consensus, ReviewConsensusKeepOurs)
	}
}
