package threeelement

import (
	"errors"
	"slices"
	"sort"
)

// This file turns the reviews of a merge proposal into a proposal that can be
// handed on.
//
// The review aggregation reports what reviewers said about each conflicted
// identity. It stops there on purpose: a unanimous answer is a proposal, not an
// acceptance, and the aggregation has no path that writes anything. But a
// reviewer who answered unanimously has, in effect, said which of the two
// declarations should be taken -- and until that answer becomes a candidate
// model, the conflict stays open and the proposal cannot be used.
//
// This file does that turning, and nothing more:
//
//   - only a unanimous answer is applied; a split, a deferral and an unanswered
//     conflict stay open;
//   - the value that is applied is the declaration as the side wrote it, taken
//     from that side's own model, not from the conflict's summary;
//   - an identity a side declares more than once is not applied, because the
//     change could not be attributed to one declaration;
//   - the result is a proposal: it is not written, and it does not accept Owner
//     meaning. Writing it goes through the existing Acceptance/Writer
//     qualification.

// Why an identity stayed open. The values name what blocked the application, so
// a reader learns what has to happen next without guessing.
const (
	// ReviewResolutionReasonSplit: the reviewers disagreed.
	ReviewResolutionReasonSplit = "reviewers-disagreed"
	// ReviewResolutionReasonDeferred: every reviewer declined to choose.
	ReviewResolutionReasonDeferred = "reviewers-deferred"
	// ReviewResolutionReasonUnreviewed: nobody answered.
	ReviewResolutionReasonUnreviewed = "nobody-reviewed-it"
	// ReviewResolutionReasonNotAggregated: the aggregation says nothing about
	// this identity.
	ReviewResolutionReasonNotAggregated = "the-aggregation-does-not-cover-it"
	// ReviewResolutionReasonAmbiguous: the side that was to be taken declares
	// the identity more than once.
	ReviewResolutionReasonAmbiguous = "the-side-declares-it-more-than-once"
)

// AppliedReview is one identity the reviews settled.
type AppliedReview struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	// Choice is the review choice that was applied: keep-ours, keep-theirs or
	// omit.
	Choice string `json:"choice"`
	// Consensus is the aggregation's verdict this application rests on.
	Consensus string `json:"consensus"`
}

// UnresolvedReview is one identity the reviews did not settle.
type UnresolvedReview struct {
	Category string `json:"category"`
	ID       string `json:"id"`
	// Consensus is the aggregation's verdict, or "not-aggregated" when the
	// aggregation says nothing about this identity.
	Consensus string `json:"consensus"`
	// Reason names what blocked the application.
	Reason string `json:"reason"`
}

// ReviewResolution is the outcome of applying unanimous reviews to a proposal.
type ReviewResolution struct {
	SchemaVersion string `json:"schemaVersion"`
	// Resolved is the proposal with the unanimously reviewed identities applied.
	// The identities that stayed open are absent from it, as they are from the
	// merged model they came from.
	Resolved ThreeElementModel `json:"resolved"`
	// Applied lists the identities the reviews settled, in identity order.
	Applied []AppliedReview `json:"applied"`
	// Unresolved lists the identities that stayed open, in identity order.
	Unresolved []UnresolvedReview `json:"unresolved,omitempty"`
	// AuthorityLimits states what this outcome does not establish.
	AuthorityLimits []string `json:"authorityLimits,omitempty"`
}

// ReviewResolutionAuthorityLimits states what a resolution does not establish.
func ReviewResolutionAuthorityLimits() []string {
	return []string{
		"resolution-applies-unanimous-reviews-only",
		"a-resolved-model-is-a-proposal-not-a-source-write",
		"resolution-does-not-accept-owner-meaning",
		"an-ambiguous-declaration-is-not-applied",
		"an-unresolved-identity-is-absent-from-the-resolved-model",
		"resolution-is-read-only-and-writes-no-source",
	}
}

// ResolveReviews applies the unanimous reviews of one merge proposal.
//
// The two sides' models are the inputs for the values that get applied: the
// conflict carries only a summary of each side's declaration, and a summary is
// not something an element can be rebuilt from.
//
// A merge without conflicts has nothing to resolve, and the result says so
// rather than inventing an empty resolution. An aggregation about another merge
// is refused: applying it would close conflicts nobody reviewed.
func ResolveReviews(merge MergeResult, ours, theirs ThreeElementModel, aggregation ReviewAggregation) (ReviewResolution, error) {
	if merge.SchemaVersion == "" {
		return ReviewResolution{}, errors.New("a merge result is required")
	}
	if aggregation.SchemaVersion == "" {
		return ReviewResolution{}, errors.New("a review aggregation is required")
	}
	if aggregation.MergeStatus != merge.Status {
		return ReviewResolution{}, errors.New(
			"the review aggregation is about another merge: " + aggregation.MergeStatus + " against " + merge.Status)
	}

	// A matching status and conflict identity do not identify the declarations
	// the review was about. A legacy report without the complete revision record
	// must be regenerated rather than applied to another merge.
	if len(merge.Revisions) != len(mergeProposalSideOrder) || !slices.Equal(aggregation.Revisions, merge.Revisions) {
		return ReviewResolution{}, errors.New("the review aggregation is about another merge or lacks its three revisions; merge and aggregate again")
	}
	for i, revision := range merge.Revisions {
		if revision.Side != mergeProposalSideOrder[i] || revision.Fingerprint == "" || revision.DeclarationFingerprint == "" {
			return ReviewResolution{}, errors.New("the merge lacks complete declaration revisions; merge and aggregate again")
		}
	}

	resolution := ReviewResolution{
		SchemaVersion:   "tei.three-element.review-resolution/v0",
		Resolved:        merge.Merged,
		AuthorityLimits: ReviewResolutionAuthorityLimits(),
	}

	// The merged model is the base of the resolution: it already carries every
	// identity the merge applied without conflict.
	if len(merge.Conflicts) == 0 {
		resolution.Resolved.ModelFingerprint = ModelFingerprint(resolution.Resolved)
		return resolution, nil
	}

	reviewed := map[mergeKey]IdentityReview{}
	for _, identity := range aggregation.Identities {
		reviewed[mergeKey{identity.Category, identity.ID}] = identity
	}

	conflicts := append([]MergeConflict(nil), merge.Conflicts...)
	sort.SliceStable(conflicts, func(a, b int) bool {
		if conflicts[a].Category != conflicts[b].Category {
			return conflicts[a].Category < conflicts[b].Category
		}
		return conflicts[a].ID < conflicts[b].ID
	})

	for _, conflict := range conflicts {
		key := mergeKey{conflict.Category, conflict.ID}
		identity, ok := reviewed[key]
		if !ok {
			resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
				Category: conflict.Category, ID: conflict.ID,
				Consensus: "not-aggregated", Reason: ReviewResolutionReasonNotAggregated,
			})
			continue
		}
		switch identity.Consensus {
		case ReviewConsensusKeepOurs:
			if !applyDeclaration(&resolution.Resolved, conflict.Category, conflict.ID, ours) {
				resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
					Category: conflict.Category, ID: conflict.ID,
					Consensus: identity.Consensus, Reason: ReviewResolutionReasonAmbiguous,
				})
				continue
			}
			resolution.Applied = append(resolution.Applied, AppliedReview{
				Category: conflict.Category, ID: conflict.ID,
				Choice: ReviewChoiceKeepOurs, Consensus: identity.Consensus,
			})
		case ReviewConsensusKeepTheirs:
			if !applyDeclaration(&resolution.Resolved, conflict.Category, conflict.ID, theirs) {
				resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
					Category: conflict.Category, ID: conflict.ID,
					Consensus: identity.Consensus, Reason: ReviewResolutionReasonAmbiguous,
				})
				continue
			}
			resolution.Applied = append(resolution.Applied, AppliedReview{
				Category: conflict.Category, ID: conflict.ID,
				Choice: ReviewChoiceKeepTheirs, Consensus: identity.Consensus,
			})
		case ReviewConsensusOmit:
			// The reviewers agreed to leave the identity out. The merged model
			// already omits it, so nothing is copied; the decision is recorded so
			// a reader knows the conflict was closed rather than missed.
			resolution.Applied = append(resolution.Applied, AppliedReview{
				Category: conflict.Category, ID: conflict.ID,
				Choice: ReviewChoiceOmit, Consensus: identity.Consensus,
			})
		case ReviewConsensusSplit:
			resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
				Category: conflict.Category, ID: conflict.ID,
				Consensus: identity.Consensus, Reason: ReviewResolutionReasonSplit,
			})
		case ReviewConsensusDeferred:
			resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
				Category: conflict.Category, ID: conflict.ID,
				Consensus: identity.Consensus, Reason: ReviewResolutionReasonDeferred,
			})
		default:
			resolution.Unresolved = append(resolution.Unresolved, UnresolvedReview{
				Category: conflict.Category, ID: conflict.ID,
				Consensus: identity.Consensus, Reason: ReviewResolutionReasonUnreviewed,
			})
		}
	}

	resolution.Resolved.ModelFingerprint = ModelFingerprint(resolution.Resolved)
	return resolution, nil
}

// applyDeclaration copies one identity from a side's model into the resolved
// model.
//
// It reports false when the side declares the identity more than once: the
// change could not be attributed to one declaration, so applying either would
// be a guess. An identity the side does not declare at all is also refused.
func applyDeclaration(target *ThreeElementModel, category, id string, side ThreeElementModel) bool {
	switch category {
	case DiffCategoryData:
		found := 0
		var element DataElement
		for _, item := range side.DataElements {
			if item.ID == id {
				found++
				element = item
			}
		}
		if found != 1 {
			return false
		}
		target.DataElements = upsertDataElement(target.DataElements, element)
		return true
	case DiffCategoryFunction:
		found := 0
		var element FunctionElement
		for _, item := range side.FunctionElements {
			if item.ID == id {
				found++
				element = item
			}
		}
		if found != 1 {
			return false
		}
		target.FunctionElements = upsertFunctionElement(target.FunctionElements, element)
		return true
	case DiffCategoryBusiness:
		found := 0
		var element BusinessElement
		for _, item := range side.BusinessElements {
			if item.ID == id {
				found++
				element = item
			}
		}
		if found != 1 {
			return false
		}
		target.BusinessElements = upsertBusinessElement(target.BusinessElements, element)
		return true
	case DiffCategoryCrossReference:
		found := 0
		var element CrossReference
		for _, item := range side.CrossReferences {
			if item.ID == id {
				found++
				element = item
			}
		}
		if found != 1 {
			return false
		}
		target.CrossReferences = upsertCrossReference(target.CrossReferences, element)
		return true
	case DiffCategoryCRUD:
		found := 0
		var element CRUDDefinition
		for _, item := range side.CRUDDefinitions {
			if item.ID == id {
				found++
				element = item
			}
		}
		if found != 1 {
			return false
		}
		target.CRUDDefinitions = upsertCRUDDefinition(target.CRUDDefinitions, element)
		return true
	}
	return false
}

// The upsert helpers keep the resolved model in identity order, so the same
// inputs always produce the same bytes.

// upsertDataElement puts one Data element into a list, replacing an element
// with the same ID and keeping the list sorted by ID.
func upsertDataElement(list []DataElement, element DataElement) []DataElement {
	out := make([]DataElement, 0, len(list)+1)
	replaced := false
	for _, item := range list {
		if item.ID == element.ID {
			out = append(out, element)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, element)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// upsertFunctionElement puts one Function element into a list, replacing an
// element with the same ID and keeping the list sorted by ID.
func upsertFunctionElement(list []FunctionElement, element FunctionElement) []FunctionElement {
	out := make([]FunctionElement, 0, len(list)+1)
	replaced := false
	for _, item := range list {
		if item.ID == element.ID {
			out = append(out, element)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, element)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// upsertBusinessElement puts one Business element into a list, replacing an
// element with the same ID and keeping the list sorted by ID.
func upsertBusinessElement(list []BusinessElement, element BusinessElement) []BusinessElement {
	out := make([]BusinessElement, 0, len(list)+1)
	replaced := false
	for _, item := range list {
		if item.ID == element.ID {
			out = append(out, element)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, element)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// upsertCrossReference puts one CrossReference into a list, replacing an entry
// with the same ID and keeping the list sorted by ID.
func upsertCrossReference(list []CrossReference, element CrossReference) []CrossReference {
	out := make([]CrossReference, 0, len(list)+1)
	replaced := false
	for _, item := range list {
		if item.ID == element.ID {
			out = append(out, element)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, element)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// upsertCRUDDefinition puts one CRUD definition into a list, replacing an entry
// with the same ID and keeping the list sorted by ID.
func upsertCRUDDefinition(list []CRUDDefinition, element CRUDDefinition) []CRUDDefinition {
	out := make([]CRUDDefinition, 0, len(list)+1)
	replaced := false
	for _, item := range list {
		if item.ID == element.ID {
			out = append(out, element)
			replaced = true
			continue
		}
		out = append(out, item)
	}
	if !replaced {
		out = append(out, element)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}
