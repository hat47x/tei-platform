package threeelement

import (
	"strings"
	"testing"
)

// This file demonstrates the remediation procedure the parallel-editing design
// names in §6-2: when a proposal goes stale because the ancestor moved, the
// procedure is to merge again against the new ancestor and to qualify the new
// proposal. The steps below are exactly what a caller does; no new function is
// added, because the pieces already exist and the value here is to prove the
// loop closes without inventing a fourth command.

// remergeFixture builds a model with one Data element.
func remergeFixture(name string, data ...DataElement) ThreeElementModel {
	model := NewThreeElementModel("remerge-probe", "Remerge probe")
	model.DataElements = data
	return model
}

// The full remediation: a proposal goes stale when the ancestor moves, merging
// against the new ancestor produces a new proposal, and that new proposal is
// current. The old proposal stays stale, so the two can never be confused.
func TestRemergeClosesAStaleProposal(t *testing.T) {
	// Two actors edit the same identity against the ancestor they both read.
	base := remergeFixture("base", dataElement("order", "Order"))
	ours := remergeFixture("base", dataElement("order", "Order (ours)"))
	theirs := remergeFixture("base", dataElement("order", "Order (theirs)"))

	original := MergeModels(base, ours, theirs)
	if original.Status != MergeStatusConflicted {
		t.Fatalf("the fixture does not conflict: %+v", original)
	}

	// Before anything moves, the proposal is current.
	verdict, err := QualifyMergeProposal(original, base, ours, theirs)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if verdict.Status != MergeProposalCurrent {
		t.Fatalf("status = %q, want %q", verdict.Status, MergeProposalCurrent)
	}

	// The ancestor moves underneath the proposal: the owner accepts a rename.
	movedBase := remergeFixture("base", dataElement("order", "Order (renamed)"))
	stale, err := QualifyMergeProposal(original, movedBase, ours, theirs)
	if err != nil {
		t.Fatalf("qualify after the move: %v", err)
	}
	if stale.Status != MergeProposalStale {
		t.Fatalf("status = %q, want %q", stale.Status, MergeProposalStale)
	}
	if len(stale.MovedSides) != 1 || stale.MovedSides[0] != MergeProposalSideBase {
		t.Fatalf("moved sides = %v, want [%s]", stale.MovedSides, MergeProposalSideBase)
	}

	// The remediation is to merge again against the ancestor as it is now, with
	// the two sides as the actors still hold them.
	remerged := MergeModels(movedBase, ours, theirs)
	if remerged.Status != MergeStatusConflicted {
		t.Fatalf("the re-merge lost the conflict: %+v", remerged)
	}

	// The new proposal stands on the moved ancestor, so it is current.
	after, err := QualifyMergeProposal(remerged, movedBase, ours, theirs)
	if err != nil {
		t.Fatalf("qualify the re-merged proposal: %v", err)
	}
	if after.Status != MergeProposalCurrent {
		t.Fatalf("status = %q, want %q", after.Status, MergeProposalCurrent)
	}

	// The old proposal stays stale against the same files: the remediation did
	// not rewrite history, it produced a new proposal.
	again, err := QualifyMergeProposal(original, movedBase, ours, theirs)
	if err != nil {
		t.Fatalf("re-qualify the old proposal: %v", err)
	}
	if again.Status != MergeProposalStale {
		t.Fatalf("the old proposal became current after the remediation: %+v", again)
	}
	// The two proposals are distinguishable by the versions they record.
	if original.Revisions[0].Fingerprint == remerged.Revisions[0].Fingerprint {
		t.Fatalf("the re-merged proposal records the old ancestor as its base")
	}
}

// Both sides can move too: each actor may have committed more work since the
// first merge. The remediation is the same merge against the three current
// files, and the qualification answers for the new proposal.
func TestRemergeAfterBothSidesMoved(t *testing.T) {
	base := remergeFixture("base", dataElement("order", "Order"))
	ours := remergeFixture("base", dataElement("order", "Order (ours)"))
	theirs := remergeFixture("base", dataElement("order", "Order (theirs)"))
	original := MergeModels(base, ours, theirs)

	// Each side gains a second identity, the way continued work would.
	oursLater := remergeFixture("base",
		dataElement("order", "Order (ours)"),
		dataElement("invoice", "Invoice (ours)"))
	theirsLater := remergeFixture("base",
		dataElement("order", "Order (theirs)"),
		dataElement("invoice", "Invoice (theirs)"))
	movedBase := remergeFixture("base", dataElement("order", "Order (renamed)"))

	stale, err := QualifyMergeProposal(original, movedBase, oursLater, theirsLater)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if stale.Status != MergeProposalStale {
		t.Fatalf("status = %q, want %q", stale.Status, MergeProposalStale)
	}
	if len(stale.MovedSides) != 3 {
		t.Fatalf("moved sides = %v, want all three", stale.MovedSides)
	}

	remerged := MergeModels(movedBase, oursLater, theirsLater)
	after, err := QualifyMergeProposal(remerged, movedBase, oursLater, theirsLater)
	if err != nil {
		t.Fatalf("qualify the re-merged proposal: %v", err)
	}
	if after.Status != MergeProposalCurrent {
		t.Fatalf("status = %q, want %q", after.Status, MergeProposalCurrent)
	}
}

// The re-merged proposal still refuses to guess: the identity both sides changed
// is still in conflict, and the addition each side made alone is applied.
func TestRemergedProposalKeepsTheSameConflictShape(t *testing.T) {
	base := remergeFixture("base", dataElement("order", "Order"))
	ours := remergeFixture("base", dataElement("order", "Order (ours)"))
	theirs := remergeFixture("base", dataElement("order", "Order (theirs)"))
	original := MergeModels(base, ours, theirs)

	movedBase := remergeFixture("base", dataElement("order", "Order (renamed)"))
	remerged := MergeModels(movedBase, ours, theirs)

	if remerged.Status != original.Status {
		t.Fatalf("status = %q, want %q", remerged.Status, original.Status)
	}
	if len(remerged.Conflicts) != len(original.Conflicts) {
		t.Fatalf("conflicts = %d, want %d", len(remerged.Conflicts), len(original.Conflicts))
	}
	if remerged.Conflicts[0].ID != original.Conflicts[0].ID {
		t.Fatalf("the conflicted identity changed: %q vs %q",
			remerged.Conflicts[0].ID, original.Conflicts[0].ID)
	}
	// The base value recorded in the conflict is the moved ancestor's value, so
	// a reviewer sees what the new ancestor actually says.
	if !strings.Contains(remerged.Conflicts[0].Base, "Order (renamed)") {
		t.Fatalf("the conflict's base value does not name the moved ancestor's value: %q",
			remerged.Conflicts[0].Base)
	}
}
