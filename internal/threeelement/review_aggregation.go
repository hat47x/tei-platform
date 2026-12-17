package threeelement

import (
	"errors"
	"sort"
	"strings"
)

// This file aggregates what several reviewers said about the conflicted
// identities of one merge proposal.
//
// The boundary is the one the merge keeps, one step further out. A merge says
// which identities it refused to resolve; reviewers say what they would do with
// each of those. Aggregating the answers is NOT resolving the conflict:
//
//   - a unanimous answer is reported as a proposal to apply, not as a decision;
//   - a split answer is reported as a split, and the disagreement is kept;
//   - a conflict no reviewer answered is reported as unreviewed, not as
//     agreement;
//   - a reviewer's answer about an identity that is not in conflict is reported
//     as extra, because it would otherwise silently widen the proposal.
//
// Owner acceptance stays where it was: this file has no path that sets it.

// ReviewChoice is the closed vocabulary of what a reviewer proposes for one
// conflicted identity.
const (
	// ReviewChoiceKeepOurs: take our side's declaration.
	ReviewChoiceKeepOurs = "keep-ours"
	// ReviewChoiceKeepTheirs: take their side's declaration.
	ReviewChoiceKeepTheirs = "keep-theirs"
	// ReviewChoiceOmit: leave the identity out of the merged model.
	ReviewChoiceOmit = "omit"
	// ReviewChoiceDefer: the reviewer declines to choose.
	ReviewChoiceDefer = "defer"
)

var (
	reviewChoiceList = []string{ReviewChoiceKeepOurs, ReviewChoiceKeepTheirs, ReviewChoiceOmit, ReviewChoiceDefer}
	reviewChoices    = sliceToSet(reviewChoiceList)
)

// ReviewChoices returns the closed set of review choices.
func ReviewChoices() []string {
	out := make([]string, len(reviewChoiceList))
	copy(out, reviewChoiceList)
	return out
}

// ReviewConsensus is the closed vocabulary of what the reviewers jointly said.
const (
	// ReviewConsensusKeepOurs: every reviewer who answered chose our side, and
	// at least one answered.
	ReviewConsensusKeepOurs = "unanimous-keep-ours"
	// ReviewConsensusKeepTheirs: every answering reviewer chose their side.
	ReviewConsensusKeepTheirs = "unanimous-keep-theirs"
	// ReviewConsensusOmit: every answering reviewer chose omission.
	ReviewConsensusOmit = "unanimous-omit"
	// ReviewConsensusDeferred: every reviewer declined to choose.
	ReviewConsensusDeferred = "deferred"
	// ReviewConsensusSplit: the answers differ.
	ReviewConsensusSplit = "split"
	// ReviewConsensusUnreviewed: no reviewer answered this identity.
	ReviewConsensusUnreviewed = "unreviewed"
)

var (
	reviewConsensusList = []string{
		ReviewConsensusKeepOurs, ReviewConsensusKeepTheirs, ReviewConsensusOmit,
		ReviewConsensusDeferred, ReviewConsensusSplit, ReviewConsensusUnreviewed,
	}
	reviewConsensusValues = sliceToSet(reviewConsensusList)
)

// ReviewConsensuses returns the closed set of consensus values.
func ReviewConsensuses() []string {
	out := make([]string, len(reviewConsensusList))
	copy(out, reviewConsensusList)
	return out
}

// ReviewAuthorityLimits states what an aggregation does not establish.
func ReviewAuthorityLimits() []string {
	return []string{
		"aggregation-reports-what-reviewers-said",
		"aggregation-does-not-resolve-a-conflict",
		"unanimous-answers-are-a-proposal-not-an-acceptance",
		"aggregation-does-not-accept-owner-meaning",
		"unreviewed-conflicts-are-not-agreement",
		"aggregation-does-not-decide-who-may-review",
	}
}

// ReviewDecision is one reviewer's proposal for one conflicted identity.
type ReviewDecision struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	Choice   string `json:"choice"` // one of reviewChoiceList
	Note     string `json:"note,omitempty"`
}

// MergeReview is one reviewer's answer about one merge proposal.
//
// Reviewer names the person or agent. Role is free text on purpose: the
// implementation does not know which roles are allowed to review, and inventing
// a closed vocabulary for that would look like an authority decision.
type MergeReview struct {
	Reviewer  string           `json:"reviewer"`
	Role      string           `json:"role,omitempty"`
	Decisions []ReviewDecision `json:"decisions"`
}

// IdentityReview is the aggregated view of one conflicted identity.
type IdentityReview struct {
	Category  string `json:"category"`
	ID        string `json:"id"`
	Kind      string `json:"kind"` // the merge conflict kind
	Consensus string `json:"consensus"`
	// Chosen is the choice a unanimous answer proposes. It is empty unless the
	// consensus is unanimous, because a split has no chosen value.
	Chosen string `json:"chosen,omitempty"`
	// AnsweredBy lists the reviewers who answered, sorted.
	AnsweredBy []string `json:"answeredBy,omitempty"`
	// Split names the distinct choices when the answers differ, sorted.
	Split []string `json:"split,omitempty"`
	// DeferredBy lists the reviewers who declined to choose.
	DeferredBy []string `json:"deferredBy,omitempty"`
}

// ExtraDecision is a review decision about an identity the merge did not leave
// in conflict. It is reported instead of dropped: it might mean the reviewer
// looked at a different proposal, which a reader has to know.
type ExtraDecision struct {
	Reviewer string `json:"reviewer"`
	Category string `json:"category"`
	ID       string `json:"id"`
	Choice   string `json:"choice"`
}

// ReviewAggregation is the result of aggregating several reviews of one merge.
type ReviewAggregation struct {
	SchemaVersion   string                  `json:"schemaVersion"`
	MergeStatus     string                  `json:"mergeStatus"`
	Revisions       []MergeProposalRevision `json:"revisions,omitempty"`
	Reviewers       []string                `json:"reviewers"`
	Identities      []IdentityReview        `json:"identities"`
	ExtraDecisions  []ExtraDecision         `json:"extraDecisions,omitempty"`
	Unresolved      []string                `json:"unresolved,omitempty"`
	AuthorityLimits []string                `json:"authorityLimits,omitempty"`
}

// AggregateReviews combines several reviews of one merge proposal.
//
// The merge result supplies the conflicted identities: an aggregation without a
// merge would have no subject and is refused. Reviewer names must be distinct,
// because two decisions under one name cannot be attributed.
func AggregateReviews(merge MergeResult, reviews []MergeReview) (ReviewAggregation, error) {
	if merge.SchemaVersion == "" {
		return ReviewAggregation{}, errors.New("review aggregation requires a merge result")
	}
	aggregation := ReviewAggregation{
		SchemaVersion:   "tei.three-element.review-aggregation/v0",
		MergeStatus:     merge.Status,
		Revisions:       append([]MergeProposalRevision(nil), merge.Revisions...),
		AuthorityLimits: ReviewAuthorityLimits(),
	}

	seen := map[string]bool{}
	for _, review := range reviews {
		name := strings.TrimSpace(review.Reviewer)
		if name == "" {
			return ReviewAggregation{}, errors.New("a review has no reviewer")
		}
		if seen[name] {
			return ReviewAggregation{}, errors.New("reviewer " + name + " is named more than once")
		}
		seen[name] = true
		aggregation.Reviewers = append(aggregation.Reviewers, name)
	}
	sort.Strings(aggregation.Reviewers)

	// A conflicted identity is the subject of the aggregation. A merge with no
	// conflicts has nothing to review, which is reported rather than silently
	// producing an empty table.
	conflicts := map[mergeKey]MergeConflict{}
	for _, conflict := range merge.Conflicts {
		conflicts[mergeKey{conflict.Category, conflict.ID}] = conflict
	}
	if len(conflicts) == 0 {
		aggregation.Unresolved = append(aggregation.Unresolved, "the merge has no conflicted identity to review")
		return aggregation, nil
	}

	choices := map[mergeKey][]struct {
		reviewer string
		choice   string
	}{}
	for _, review := range reviews {
		for _, decision := range review.Decisions {
			key := mergeKey{decision.Category, decision.ID}
			if _, ok := conflicts[key]; !ok {
				aggregation.ExtraDecisions = append(aggregation.ExtraDecisions, ExtraDecision{
					Reviewer: review.Reviewer, Category: decision.Category,
					ID: decision.ID, Choice: decision.Choice,
				})
				continue
			}
			if _, ok := reviewChoices[decision.Choice]; !ok {
				return ReviewAggregation{}, errors.New("reviewer " + review.Reviewer +
					" names an unknown choice " + decision.Choice)
			}
			choices[key] = append(choices[key], struct {
				reviewer string
				choice   string
			}{review.Reviewer, decision.Choice})
		}
	}

	keys := make([]mergeKey, 0, len(conflicts))
	for key := range conflicts {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].category != keys[j].category {
			return keys[i].category < keys[j].category
		}
		return keys[i].id < keys[j].id
	})

	for _, key := range keys {
		identity := IdentityReview{
			Category: key.category,
			ID:       key.id,
			Kind:     conflicts[key].Kind,
		}
		answers := choices[key]
		distinct := map[string]bool{}
		var deferring []string
		for _, answer := range answers {
			if answer.choice == ReviewChoiceDefer {
				deferring = append(deferring, answer.reviewer)
				continue
			}
			distinct[answer.choice] = true
			identity.AnsweredBy = append(identity.AnsweredBy, answer.reviewer)
		}
		sort.Strings(identity.AnsweredBy)
		sort.Strings(deferring)
		identity.DeferredBy = deferring

		for choice := range distinct {
			identity.Split = append(identity.Split, choice)
		}
		sort.Strings(identity.Split)

		switch {
		case len(answers) == 0:
			identity.Consensus = ReviewConsensusUnreviewed
		case len(distinct) == 0:
			identity.Consensus = ReviewConsensusDeferred
		case len(distinct) == 1 && len(deferring) > 0:
			// Some reviewers chose and some deferred: that is not unanimity.
			identity.Consensus = ReviewConsensusSplit
		case len(distinct) == 1:
			single := identity.Split[0]
			switch single {
			case ReviewChoiceKeepOurs:
				identity.Consensus = ReviewConsensusKeepOurs
			case ReviewChoiceKeepTheirs:
				identity.Consensus = ReviewConsensusKeepTheirs
			case ReviewChoiceOmit:
				identity.Consensus = ReviewConsensusOmit
			}
			identity.Chosen = single
		default:
			identity.Consensus = ReviewConsensusSplit
		}
		aggregation.Identities = append(aggregation.Identities, identity)
	}
	return aggregation, nil
}
