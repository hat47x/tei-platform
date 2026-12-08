package sharedacceptance

import (
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// This file connects the write side of parallel editing to the semantic side.
//
// The design (plan/workstreams/SEMANTIC_MERGE_AND_PARALLEL_EDITING_DESIGN_2026-12.md
// §6-5) asks for one synthetic test that ties the concurrent-write side (#4558's
// current qualification and this package's cooperative lock) to the semantic side
// (the three-element merge, the change claims made before writing, and the review
// aggregation).
//
// What the test shows:
//
//   - Two actors who change the same identity are detected: the claim check reports
//     the overlap, and the merge leaves that identity in conflict.
//   - A writer that arrives while another writer holds the Workspace is refused and
//     the Source does not change.
//   - The review aggregation reports what reviewers said. It does not resolve the
//     conflict, and no answer becomes an acceptance.
//
// What it does NOT show, and must not be read as showing:
//
//   - The three-element analysis model and the Workspace Source are different
//     objects. This test exercises both boundaries in one scenario; it does not
//     claim that the three-element model is stored in the Workspace.
//   - A claim is a declaration. A writer that never consults the claim check is not
//     excluded by it; only the cooperative lock refuses a concurrent write, and only
//     between actors that use it.
//   - Nothing here accepts Owner meaning. The three-element side produces proposals
//     and reports; the write side accepts a reviewed candidate under the existing
//     Acceptance contract.

// parallelEditingModel builds a three-element model with one Data element.
func parallelEditingModel(name string) threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("parallel-editing-probe", "Parallel editing probe")
	model.DataElements = []threeelement.DataElement{{ID: "order", Name: name}}
	model.Diagnostics = nil
	model.AuthorityLimits = nil
	return model
}

// Two actors edit the same identity while another writer holds the Workspace:
// the overlap is reported, the merge leaves the identity in conflict, the second
// write is refused, and the Source does not change.
func TestConcurrentEditingReportsTheOverlapAndRefusesTheSecondWrite(t *testing.T) {
	// The semantic side: two edits of one identity against a common ancestor.
	base := parallelEditingModel("Order")
	ours := parallelEditingModel("Order (ours)")
	theirs := parallelEditingModel("Order (theirs)")

	proposal := threeelement.MergeModels(base, ours, theirs)
	if proposal.Status != threeelement.MergeStatusConflicted {
		t.Fatalf("merge status = %q, want conflicted: both sides changed one identity", proposal.Status)
	}
	if len(proposal.Conflicts) != 1 {
		t.Fatalf("the merge reported %d conflicts, want 1: %+v", len(proposal.Conflicts), proposal.Conflicts)
	}
	// The conflicted identity is omitted from the proposal, not guessed into it.
	for _, element := range proposal.Merged.DataElements {
		if element.ID == "order" {
			t.Fatalf("the conflicted identity was applied to the merged model: %+v", element)
		}
	}

	// The claim side: both actors declared the same identity before writing.
	claimReport, err := threeelement.CheckClaims([]threeelement.EditScope{
		{
			Actor:  "human",
			Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindChanged}},
		},
		{
			Actor:  "ai",
			Claims: []threeelement.Claim{{Category: threeelement.DiffCategoryData, ID: "order", Change: threeelement.DiffKindChanged}},
		},
	}, proposal.Conflicts)
	if err != nil {
		t.Fatalf("claim check: %v", err)
	}
	if claimReport.Status != threeelement.ClaimStatusContended {
		t.Fatalf("claim status = %q, want %q", claimReport.Status, threeelement.ClaimStatusContended)
	}
	if claimReport.OverlappedIdentities != 1 {
		t.Fatalf("overlapped identities = %d, want 1", claimReport.OverlappedIdentities)
	}
	// A claim on an identity the merge left unresolved is reported too: that
	// identity is not writable until somebody resolves it. The count is of
	// distinct identities, like the overlap count, not of actors.
	if claimReport.ConflictedClaims != 1 {
		t.Fatalf("conflicted claims = %d, want 1: the unresolved identity was claimed", claimReport.ConflictedClaims)
	}
	if len(claimReport.Conflicts) != 2 {
		t.Fatalf("the claim report listed %d conflicts, want 2: the overlap and the unresolved identity",
			len(claimReport.Conflicts))
	}

	// The write side: a second writer that arrives while the Workspace is locked
	// is refused, and the Source does not change.
	root := scratchWorkspace(t)
	before := revisionOfDir(t, root)
	candidate := mustJSON(t, unitPriceCandidate(before))
	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	guard, err := acquireSourceAcceptLock(files)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := accept(root, candidate, acceptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Decision != "refused" || decision.SourceChanged ||
		!hasCode(refusalCodes(decision), "SOURCE_ACCEPT_BUSY") {
		t.Fatalf("the concurrent write was not refused: %+v", decision)
	}
	if actual := revisionOfDir(t, root); actual != before {
		t.Fatalf("the refused write changed the Source: %s != %s", actual, before)
	}
	if err := guard.release(); err != nil {
		t.Fatal(err)
	}
	accepted, err := accept(root, candidate, acceptOptions{})
	if err != nil || accepted.Decision != "accepted" {
		t.Fatalf("the write after the lock was released failed: %+v, %v", accepted, err)
	}
}

// The reviews of a conflicted identity are reported, and nothing more: an
// unreviewed conflict is not agreement, a split is not a choice, and neither
// touches the write side.
func TestConcurrentEditingReviewsReportWithoutResolving(t *testing.T) {
	base := parallelEditingModel("Order")
	ours := parallelEditingModel("Order (ours)")
	theirs := parallelEditingModel("Order (theirs)")
	proposal := threeelement.MergeModels(base, ours, theirs)

	unreviewed, err := threeelement.AggregateReviews(proposal, nil)
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if len(unreviewed.Identities) != 1 {
		t.Fatalf("the aggregation reported %d identities, want 1", len(unreviewed.Identities))
	}
	if unreviewed.Identities[0].Consensus != threeelement.ReviewConsensusUnreviewed {
		t.Fatalf("consensus = %q, want %q: no review is not agreement",
			unreviewed.Identities[0].Consensus, threeelement.ReviewConsensusUnreviewed)
	}
	if unreviewed.Identities[0].Chosen != "" {
		t.Fatalf("an unreviewed conflict reported a chosen value: %q", unreviewed.Identities[0].Chosen)
	}

	split, err := threeelement.AggregateReviews(proposal, []threeelement.MergeReview{
		{
			Reviewer: "human",
			Decisions: []threeelement.ReviewDecision{{
				Category: threeelement.DiffCategoryData, ID: "order",
				Choice: threeelement.ReviewChoiceKeepOurs,
			}},
		},
		{
			Reviewer: "ai",
			Decisions: []threeelement.ReviewDecision{{
				Category: threeelement.DiffCategoryData, ID: "order",
				Choice: threeelement.ReviewChoiceKeepTheirs,
			}},
		},
	})
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if split.Identities[0].Consensus != threeelement.ReviewConsensusSplit {
		t.Fatalf("consensus = %q, want %q", split.Identities[0].Consensus, threeelement.ReviewConsensusSplit)
	}
	if split.Identities[0].Chosen != "" {
		t.Fatalf("a split review reported a chosen value: %q", split.Identities[0].Chosen)
	}
	// The proposal itself is unchanged by the reviews: they do not write into it.
	if proposal.Status != threeelement.MergeStatusConflicted || len(proposal.Conflicts) != 1 {
		t.Fatalf("the reviews changed the proposal: %+v", proposal)
	}
}

// The integration side notices the same movement the write side would refuse: an
// ancestor that moved after the proposal was computed makes the proposal stale,
// and the verdict names the side that moved.
func TestConcurrentEditingNoticesTheAncestorThatMoved(t *testing.T) {
	base := parallelEditingModel("Order")
	ours := parallelEditingModel("Order (ours)")
	theirs := parallelEditingModel("Order (theirs)")
	proposal := threeelement.MergeModels(base, ours, theirs)

	current, err := threeelement.QualifyMergeProposal(proposal, base, ours, theirs)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if current.Status != threeelement.MergeProposalCurrent {
		t.Fatalf("status = %q, want %q", current.Status, threeelement.MergeProposalCurrent)
	}

	moved := parallelEditingModel("Order (moved)")
	stale, err := threeelement.QualifyMergeProposal(proposal, moved, ours, theirs)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if stale.Status != threeelement.MergeProposalStale {
		t.Fatalf("status = %q, want %q", stale.Status, threeelement.MergeProposalStale)
	}
	if len(stale.MovedSides) != 1 || stale.MovedSides[0] != threeelement.MergeProposalSideBase {
		t.Fatalf("moved sides = %v, want [%s]", stale.MovedSides, threeelement.MergeProposalSideBase)
	}
}

// The two version spaces of parallel editing.
//
// The semantic side names versions of the analysis-model documents: a merge
// proposal records its three input fingerprints, and merge-currentness answers
// whether those documents are still the ones the proposal stands on.
//
// The write side names versions of the Workspace Source tree: an acceptance
// candidate carries BaseModelRevision, and a candidate whose base is not the
// current revision is refused instead of being applied silently.
//
// Both refuse to write over a base that moved. Neither one's base value may
// stand in for the other's: one fingerprints three model documents, the other
// snapshots the whole Workspace, and no declared mapping between an analysis
// model and the Workspace exists in this package. Wiring one to the other is
// the remaining Owner decision the design records; until then the honest
// answer is that the two checks are separate, not that either implies the
// other.
func TestTheSemanticAndWriteSideBaseChecksAreSeparateBoundaries(t *testing.T) {
	// The semantic side: a proposal over three model documents goes stale when
	// its ancestor moves.
	base := parallelEditingModel("Order")
	ours := parallelEditingModel("Order (ours)")
	theirs := parallelEditingModel("Order (theirs)")
	proposal := threeelement.MergeModels(base, ours, theirs)

	semanticCurrent, err := threeelement.QualifyMergeProposal(proposal, base, ours, theirs)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if semanticCurrent.Status != threeelement.MergeProposalCurrent {
		t.Fatalf("semantic status = %q, want %q", semanticCurrent.Status, threeelement.MergeProposalCurrent)
	}

	// The write side: a candidate over the Workspace states a base revision of
	// the Workspace, not of the model documents.
	root := scratchWorkspace(t)
	before := revisionOfDir(t, root)
	candidate := unitPriceCandidate(before)
	if candidate.BaseModelRevision == "" {
		t.Fatal("the candidate carries no base revision")
	}
	// The full accept-and-refuse behavior is covered by the existing acceptance
	// tests; here the point is only that the two base spaces are distinct, so a
	// candidate's revision is checked against the Workspace, never against the
	// model documents.

	// The values live in different spaces: the proposal's ancestor fingerprint
	// describes three model documents, the candidate's revision describes the
	// Workspace. Swapping them would be a lie neither side checks.
	if proposal.Revisions[0].Fingerprint == "" || candidate.BaseModelRevision == "" {
		t.Fatal("both sides must state a base")
	}
	// Neither side's value is derived from the other's input.
	workspaceRevision := revisionOfDir(t, root)
	if workspaceRevision == proposal.Revisions[0].Fingerprint {
		t.Fatal("the Workspace revision coincided with a model-document fingerprint; the fixture is wrong")
	}
}

// The check reads: it changes neither the inputs nor the proposal, and a
// proposal that records no version is refused rather than judged.
func TestConcurrentEditingCurrentnessChangesNothingAndRefusesUnrecordedProposals(t *testing.T) {
	base := parallelEditingModel("Order")
	ours := parallelEditingModel("Order (ours)")
	theirs := parallelEditingModel("Order (theirs)")
	proposal := threeelement.MergeModels(base, ours, theirs)

	baseBefore := threeelement.ModelFingerprint(base)
	if _, err := threeelement.QualifyMergeProposal(proposal, base, ours, theirs); err != nil {
		t.Fatalf("qualify: %v", err)
	}
	if threeelement.ModelFingerprint(base) != baseBefore {
		t.Fatal("the currentness check changed the ancestor")
	}

	unrecorded := threeelement.MergeResult{SchemaVersion: "tei.three-element.merge/v0"}
	_, err := threeelement.QualifyMergeProposal(unrecorded, base, ours, theirs)
	if err == nil {
		t.Fatal("a proposal without a version record was judged")
	}
	if !strings.Contains(err.Error(), "does not record") {
		t.Fatalf("the refusal does not say what is missing: %v", err)
	}
}

// The claim an actor declares before writing is the same name the write side
// records on the candidate's Origin, so the overlap report names the actor a
// reader will see on the Decision. This ties the pre-write claim vocabulary to
// the write-side provenance without inventing a new identity scheme.
//
// The boundary holds as everywhere else: a claim is a declaration, and the
// Origin is provenance. Neither is verified, and neither authorizes a write.
func TestClaimActorsMatchTheCandidateOriginsTheWriteSideRecords(t *testing.T) {
	// Two actors declare an overlapping scope before writing, as §4.1 does.
	claimReport, err := threeelement.CheckClaims([]threeelement.EditScope{
		{Actor: "reviewer-a", Claims: []threeelement.Claim{{
			Category: threeelement.DiffCategoryData, ID: "sales.order", Change: threeelement.DiffKindChanged}}},
		{Actor: "reviewer-b", Claims: []threeelement.Claim{{
			Category: threeelement.DiffCategoryData, ID: "sales.order", Change: threeelement.DiffKindChanged}}},
	}, nil)
	if err != nil {
		t.Fatalf("claim check: %v", err)
	}
	if claimReport.OverlappedIdentities != 1 {
		t.Fatalf("overlapped identities = %d, want 1", claimReport.OverlappedIdentities)
	}
	// The overlap names exactly the two actors that will appear on the Origins.
	overlap := claimReport.Conflicts[0]
	if overlap.Kind != threeelement.ClaimConflictSameIdentity {
		t.Fatalf("kind = %q, want %q", overlap.Kind, threeelement.ClaimConflictSameIdentity)
	}
	if len(overlap.Actors) != 2 || overlap.Actors[0] != "reviewer-a" || overlap.Actors[1] != "reviewer-b" {
		t.Fatalf("actors = %v, want [reviewer-a reviewer-b]", overlap.Actors)
	}

	// The write side records the same names on the candidates' Origins, and the
	// second write of the same actor pair is refused while the first holds the
	// Workspace.
	root := scratchWorkspace(t)
	before := revisionOfDir(t, root)
	first := unitPriceCandidate(before)
	first.Origin = Origin{Kind: "cli", Actor: "reviewer-a"}
	second := unitPriceCandidate(before)
	second.Origin = Origin{Kind: "cli", Actor: "reviewer-b"}

	files, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	guard, err := acquireSourceAcceptLock(files)
	if err != nil {
		t.Fatal(err)
	}
	secondDecision, err := accept(root, mustJSON(t, second), acceptOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if secondDecision.Decision != "refused" || secondDecision.SourceChanged ||
		!hasCode(refusalCodes(secondDecision), "SOURCE_ACCEPT_BUSY") {
		t.Fatalf("the second actor's write was not refused while the lock was held: %+v", secondDecision)
	}
	if actual := revisionOfDir(t, root); actual != before {
		t.Fatalf("the refused write changed the Source: %s != %s", actual, before)
	}
	if err := guard.release(); err != nil {
		t.Fatal(err)
	}

	// After the lock is released the first actor's write goes through, and the
	// accepted Decision carries that actor's name as provenance.
	accepted, err := accept(root, mustJSON(t, first), acceptOptions{})
	if err != nil || accepted.Decision != "accepted" {
		t.Fatalf("the first actor's write failed: %+v, %v", accepted, err)
	}
	if accepted.Origin == nil || accepted.Origin.Actor != "reviewer-a" {
		t.Fatalf("the accepted Decision lost the actor provenance: %+v", accepted.Origin)
	}
}
