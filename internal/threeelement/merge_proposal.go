package threeelement

import (
	"errors"
	"strings"
)

// This file adds the currentness qualification of a merge proposal.
//
// A merge proposal is computed from three versions: the common ancestor and the
// two edits made against it. The proposal says which identities were applied
// and which were left in conflict, but on its own it does not say which
// versions it stands on. A reader who keeps a proposal for an hour has no way
// to tell whether the files on disk are still the ones it was computed from:
// that proposal and a proposal computed against newer files look the same from
// the outside.
//
// The guard that exists today (MergeModelsWithExpectedBase) refuses a moved
// base at the moment the merge runs. That answers "is the base the version I
// read?" once. It cannot answer "is this proposal still based on the files on
// disk?" later, because the proposal does not carry that fact.
//
// So the proposal records the three versions it was computed from, and this
// file compares that record with what is on disk now. The comparison is
// read-only, and it is a statement about versions rather than about meaning:
//
//   - a current proposal is not an accepted proposal; Owner acceptance stays
//     where it was;
//   - a stale proposal is not resolved; it has to be merged again against the
//     ancestor that is current now;
//   - equal fingerprints mean equal structural content, not equal meaning;
//   - a writer that recorded no version cannot be detected from here, which is
//     the boundary #4558 keeps for writers that do not cooperate.

// The three sides of a merge, in the fixed order they are named in. The order
// is fixed rather than sorted so a reader can compare two reports position by
// position.
const (
	// MergeProposalSideBase is the common ancestor.
	MergeProposalSideBase = "base"
	// MergeProposalSideOurs is the side this proposal was computed for.
	MergeProposalSideOurs = "ours"
	// MergeProposalSideTheirs is the other side's edit.
	MergeProposalSideTheirs = "theirs"
)

var mergeProposalSideOrder = []string{
	MergeProposalSideBase, MergeProposalSideOurs, MergeProposalSideTheirs,
}

// MergeProposalSides returns the three sides in their fixed order.
func MergeProposalSides() []string {
	out := make([]string, len(mergeProposalSideOrder))
	copy(out, mergeProposalSideOrder)
	return out
}

// The verdict a currentness check gives.
const (
	// MergeProposalCurrent: the three inputs on disk are the ones the proposal
	// was computed from.
	MergeProposalCurrent = "current"
	// MergeProposalStale: at least one input moved after the proposal was
	// computed, so the proposal stands on a history the files no longer have.
	MergeProposalStale = "stale"
)

var (
	mergeProposalStatusList = []string{MergeProposalCurrent, MergeProposalStale}
	mergeProposalStatuses   = sliceToSet(mergeProposalStatusList)
)

// MergeProposalStatuses returns the closed set of currentness verdicts.
func MergeProposalStatuses() []string {
	out := make([]string, len(mergeProposalStatusList))
	copy(out, mergeProposalStatusList)
	return out
}

// MergeProposalRevision is one input version a proposal was computed from.
//
// Fingerprint is the same model fingerprint every other reader computes, so a
// proposal can be compared with a model file without either side re-deriving
// the other's digest. DeclarationFingerprint additionally binds reviewed
// declarations, including AuthorityLimits; it does not change the structural
// currentness verdict.
type MergeProposalRevision struct {
	Side                   string `json:"side"` // one of the three sides
	ModelID                string `json:"modelId,omitempty"`
	Fingerprint            string `json:"fingerprint"`
	DeclarationFingerprint string `json:"declarationFingerprint,omitempty"`
}

// MergeProposalCurrentness is the verdict on one proposal against the versions
// on disk now.
//
// Recorded is what the proposal says it was computed from; Observed is what
// the three inputs look like now. Both are reported, so a reader can see which
// side moved rather than being told only that something did.
type MergeProposalCurrentness struct {
	SchemaVersion string `json:"schemaVersion"`
	// Status is one of the closed set of verdicts.
	Status string `json:"status"`
	// Recorded is the proposal's own record of its three input versions, in the
	// fixed side order.
	Recorded []MergeProposalRevision `json:"recorded"`
	// Observed is the same three sides as they are now, in the fixed side order.
	Observed []MergeProposalRevision `json:"observed"`
	// MovedSides names the sides whose version moved, in the fixed side order.
	// It is empty for a current proposal.
	MovedSides      []string `json:"movedSides,omitempty"`
	AuthorityLimits []string `json:"authorityLimits,omitempty"`
}

// MergeProposalAuthorityLimits states what a currentness verdict does not
// establish.
func MergeProposalAuthorityLimits() []string {
	return []string{
		"currentness-compares-versions-not-meaning",
		"a-current-proposal-is-not-owner-accepted-meaning",
		"a-stale-proposal-must-be-merged-again-not-patched",
		"equal-fingerprints-are-equal-structural-content-not-equal-meaning",
		"currentness-does-not-detect-a-writer-that-recorded-no-version",
		"currentness-is-read-only-and-writes-no-source",
	}
}

// MergeProposalRevisions records the three input versions of one merge.
//
// The record is what a proposal carries so that it can be checked later; it is
// also the answer to "which version was this computed from" for a reader who
// has the proposal and nothing else.
func MergeProposalRevisions(base, ours, theirs ThreeElementModel) []MergeProposalRevision {
	return []MergeProposalRevision{
		{Side: MergeProposalSideBase, ModelID: base.ModelID, Fingerprint: ModelFingerprint(base), DeclarationFingerprint: mergeDeclarationFingerprint(base)},
		{Side: MergeProposalSideOurs, ModelID: ours.ModelID, Fingerprint: ModelFingerprint(ours), DeclarationFingerprint: mergeDeclarationFingerprint(ours)},
		{Side: MergeProposalSideTheirs, ModelID: theirs.ModelID, Fingerprint: ModelFingerprint(theirs), DeclarationFingerprint: mergeDeclarationFingerprint(theirs)},
	}
}

// QualifyMergeProposal compares the versions a proposal was computed from with
// the versions on disk now.
//
// A proposal that records no version, or that records only some of the three
// sides, is refused rather than judged: without all three fingerprints there
// is no way to say which side moved, and guessing which side to assume would
// be exactly the mistake this check exists to prevent.
func QualifyMergeProposal(proposal MergeResult, base, ours, theirs ThreeElementModel) (MergeProposalCurrentness, error) {
	if strings.TrimSpace(proposal.SchemaVersion) == "" {
		return MergeProposalCurrentness{}, errors.New("a merge proposal is required")
	}

	recorded := map[string]MergeProposalRevision{}
	for _, revision := range proposal.Revisions {
		side := strings.TrimSpace(revision.Side)
		if _, known := mergeProposalSides[side]; !known {
			return MergeProposalCurrentness{}, errors.New("the proposal records an unknown side " + revision.Side)
		}
		if _, duplicate := recorded[side]; duplicate {
			return MergeProposalCurrentness{}, errors.New("the proposal records the " + side + " version more than once")
		}
		recorded[side] = revision
	}
	for _, side := range mergeProposalSideOrder {
		revision, ok := recorded[side]
		if !ok {
			return MergeProposalCurrentness{}, errors.New(
				"the proposal does not record the " + side + " version it was computed from")
		}
		if strings.TrimSpace(revision.Fingerprint) == "" {
			return MergeProposalCurrentness{}, errors.New(
				"the proposal records no fingerprint for the " + side + " version")
		}
	}

	observed := MergeProposalRevisions(base, ours, theirs)
	verdict := MergeProposalCurrentness{
		SchemaVersion:   "tei.three-element.merge-proposal-currentness/v0",
		Status:          MergeProposalCurrent,
		AuthorityLimits: MergeProposalAuthorityLimits(),
	}
	for i, side := range mergeProposalSideOrder {
		revision := recorded[side]
		revision.Side = side
		verdict.Recorded = append(verdict.Recorded, revision)
		if revision.Fingerprint != observed[i].Fingerprint {
			verdict.MovedSides = append(verdict.MovedSides, side)
		}
	}
	verdict.Observed = observed
	if len(verdict.MovedSides) > 0 {
		verdict.Status = MergeProposalStale
	}
	return verdict, nil
}

// mergeProposalSides is the closed set of sides, kept beside the order so a
// caller can branch on a side name.
var mergeProposalSides = sliceToSet(mergeProposalSideOrder)
