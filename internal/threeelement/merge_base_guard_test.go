package threeelement

import (
	"errors"
	"testing"
)

// This file pins the base-version guard against expected values written here by
// hand: which fingerprint a merge reports, and which claim it refuses.

// guardFixture builds a data-only model with a header name.
func guardFixture(name string, data ...DataElement) ThreeElementModel {
	model := NewThreeElementModel("guard-probe", name)
	model.DataElements = data
	return model
}

// A merge with no stated expectation runs, and it still names the versions it
// combined.
func TestMergeWithoutAStatedBaseRuns(t *testing.T) {
	base := guardFixture("base", DataElement{ID: "order", Name: "Order"})
	ours := guardFixture("base", DataElement{ID: "order", Name: "Order (ours)"})
	theirs := guardFixture("base", DataElement{ID: "order", Name: "Order"})

	result, err := MergeModelsWithExpectedBase(base, ours, theirs, "")
	if err != nil {
		t.Fatalf("an empty expectation was refused: %v", err)
	}
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean", result.Status)
	}

	// The three fingerprints are the versions the merge combined, computed the
	// same way every other reader computes them.
	baseFP, oursFP, theirsFP := RevisionFingerprints(base, ours, theirs)
	if baseFP != ModelFingerprint(base) || oursFP != ModelFingerprint(ours) || theirsFP != ModelFingerprint(theirs) {
		t.Fatalf("the reported fingerprints are not the models' fingerprints")
	}
	// Theirs is the base here: only our side changed the identity. The point is
	// that the report names the fingerprint of each document that was read, not
	// that all three differ.
	if baseFP != theirsFP {
		t.Fatalf("the unchanged side was reported with a different fingerprint: %s %s", baseFP, theirsFP)
	}
	if baseFP == oursFP {
		t.Fatalf("the changed side was reported with the base's fingerprint: %s", baseFP)
	}
}

// A matching claim runs, so the guard does not block the normal case.
func TestMergeAcceptsTheStatedBase(t *testing.T) {
	base := guardFixture("base", DataElement{ID: "order", Name: "Order"})
	ours := guardFixture("base", DataElement{ID: "order", Name: "Order (ours)"})
	theirs := guardFixture("base", DataElement{ID: "order", Name: "Order"})

	result, err := MergeModelsWithExpectedBase(base, ours, theirs, ModelFingerprint(base))
	if err != nil {
		t.Fatalf("a matching claim was refused: %v", err)
	}
	if result.Status != MergeStatusClean {
		t.Fatalf("status = %q, want clean", result.Status)
	}
}

// The base moving under the caller is refused, and no partial result is handed
// back: a caller must not be able to use a proposal against the wrong history by
// accident.
func TestMergeRefusesAMovedBase(t *testing.T) {
	read := guardFixture("base", DataElement{ID: "order", Name: "Order"})
	moved := guardFixture("base", DataElement{ID: "order", Name: "Order (moved)"})
	ours := guardFixture("base", DataElement{ID: "order", Name: "Order (ours)"})
	theirs := guardFixture("base", DataElement{ID: "order", Name: "Order"})

	result, err := MergeModelsWithExpectedBase(moved, ours, theirs, ModelFingerprint(read))
	if !errors.Is(err, ErrStaleMergeBase) {
		t.Fatalf("a moved base was not refused: err=%v", err)
	}
	if result.SchemaVersion != "" || result.Status != "" || len(result.Resolutions) != 0 {
		t.Fatalf("a refused merge returned a partial result: %+v", result)
	}
}

// The claim is about the base only. Two sides that moved do not make the merge
// stale: that is the normal case the merge exists to handle.
func TestMergeGuardLooksOnlyAtTheBase(t *testing.T) {
	base := guardFixture("base", DataElement{ID: "order", Name: "Order"})
	ours := guardFixture("base", DataElement{ID: "order", Name: "Order (ours)"})
	theirs := guardFixture("base", DataElement{ID: "order", Name: "Order (theirs)"})

	result, err := MergeModelsWithExpectedBase(base, ours, theirs, ModelFingerprint(base))
	if err != nil {
		t.Fatalf("changed sides were treated as a stale base: %v", err)
	}
	if result.Status != MergeStatusConflicted {
		t.Fatalf("status = %q, want conflicted (both sides changed the same identity)", result.Status)
	}
}
