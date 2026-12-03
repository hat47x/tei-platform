package threeelement

import (
	"errors"
	"fmt"
)

// This file adds the guard that makes a merge reviewable against a moving base.
//
// A three-way merge is only meaningful against the ancestor the two sides
// actually diverged from. If the base moved after the caller read it, the merge
// still computes something -- and that something is a proposal against a
// different history, which no reader can tell from the outside because the
// response looks identical.
//
// The guard is the same shape the repository already uses for a stale snapshot
// (`crud-cell -expected-fingerprint`, `inspect -expected-fingerprint`): the
// caller states the fingerprint of the version it read, and the command refuses
// when the file no longer has it. It refuses; it does not guess which version
// the caller meant.

// ErrStaleMergeBase is returned when the base does not have the fingerprint the
// caller expected.
var ErrStaleMergeBase = errors.New("merge base does not have the expected fingerprint")

// MergeModelsWithExpectedBase is MergeModels with the caller's claim about which
// base version it read.
//
// expectedBaseFingerprint may be empty, in which case nothing is claimed and the
// merge runs as MergeModels does. A stated fingerprint that does not match the
// base is refused: continuing would produce a proposal against a history the
// caller did not read. The returned result is zero on refusal so a caller cannot
// use a partial merge by accident.
func MergeModelsWithExpectedBase(base, ours, theirs ThreeElementModel, expectedBaseFingerprint string) (MergeResult, error) {
	if expectedBaseFingerprint != "" {
		actual := ModelFingerprint(base)
		if actual != expectedBaseFingerprint {
			return MergeResult{}, fmt.Errorf("%w: base is %s, expected %s",
				ErrStaleMergeBase, actual, expectedBaseFingerprint)
		}
	}
	return MergeModels(base, ours, theirs), nil
}

// RevisionFingerprints states which version each of the three inputs was, so a
// review reader can tie a merge to the versions it combined. It is a separate
// value rather than three more fields on MergeResult because the merge result is
// already the contract; this reads the same models without changing it.
func RevisionFingerprints(base, ours, theirs ThreeElementModel) (baseFingerprint, oursFingerprint, theirsFingerprint string) {
	return ModelFingerprint(base), ModelFingerprint(ours), ModelFingerprint(theirs)
}
