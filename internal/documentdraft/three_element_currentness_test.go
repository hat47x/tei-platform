package documentdraft

import (
	"encoding/json"
	"os"
	"testing"

	"tei/internal/threeelement"
)

// This file connects the merge proposal's currentness to the draft
// re-matching, and states where the two checks are NOT the same check.
//
// The parallel-editing design (§6-2) asks for exactly this: before a merged
// proposal is used, the version it was based on has to be checked against the
// artifact as it is now. The draft re-matching already answers "did the file
// this draft was built from move?" -- but it answers with two digests (the
// structural model fingerprint and the source byte digest), while the proposal's
// currentness answers with the structural one alone.
//
// The difference matters. A model file whose bytes moved but whose structure did
// not is "stale" to the draft re-matching and "current" to the proposal. Neither
// answer is wrong: they answer different questions. A reader who treats them as
// one check will either over-refuse a proposal or under-notice a moved file,
// so the difference is pinned here.

// parallelProposal is one merge proposal and the two edited sides it was
// computed from. The sides stay as they were when the merge ran: they are what
// the two actors hold, while the ancestor is the file that may move underneath
// them.
type parallelProposal struct {
	proposal threeelement.MergeResult
	ours     threeelement.ThreeElementModel
	theirs   threeelement.ThreeElementModel
}

// proposalAgainst builds a merge proposal whose ancestor is the model file.
func proposalAgainst(t *testing.T, modelPath string) parallelProposal {
	t.Helper()
	base, err := loadThreeElementModelFile(modelPath)
	if err != nil {
		t.Fatalf("read the model: %v", err)
	}
	ours := base
	ours.DataElements = append([]threeelement.DataElement(nil), base.DataElements...)
	ours.DataElements[0].Name = base.DataElements[0].Name + " (ours)"
	theirs := base
	theirs.DataElements = append([]threeelement.DataElement(nil), base.DataElements...)
	theirs.DataElements[0].Name = base.DataElements[0].Name + " (theirs)"
	return parallelProposal{
		proposal: threeelement.MergeModels(base, ours, theirs),
		ours:     ours,
		theirs:   theirs,
	}
}

// qualify checks the proposal against the ancestor file as it is now, and
// against the two edited sides the actors still hold.
func (p parallelProposal) qualify(t *testing.T, modelPath string) threeelement.MergeProposalCurrentness {
	t.Helper()
	ancestor, err := loadThreeElementModelFile(modelPath)
	if err != nil {
		t.Fatalf("read the model: %v", err)
	}
	verdict, err := threeelement.QualifyMergeProposal(p.proposal, ancestor, p.ours, p.theirs)
	if err != nil {
		t.Fatalf("qualify: %v", err)
	}
	return verdict
}

// The two checks agree when the model itself changed: the draft is stale and
// the proposal no longer stands on the file.
func TestMergeProposalCurrentnessAndDraftReconcileAgreeOnAChangedModel(t *testing.T) {
	modelPath := diagramFixture(t)
	recorded, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram, ModelPath: modelPath})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	proposal := proposalAgainst(t, modelPath)

	// Before the change, both say "nothing moved".
	before, err := Reconcile(recorded, "")
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if before.ModelReference.Status != ModelReferenceCurrent {
		t.Fatalf("the unchanged model reference is not current: %+v", before.ModelReference)
	}
	current := proposal.qualify(t, modelPath)
	if current.Status != threeelement.MergeProposalCurrent {
		t.Fatalf("the unchanged proposal is not current: %+v", current)
	}

	// Now the model changes: rename one Data element.
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]any
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	elements := source["dataElements"].([]any)
	first := elements[0].(map[string]any)
	first["name"] = "Order (renamed)"
	changed, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelPath, changed, 0o600); err != nil {
		t.Fatal(err)
	}

	after, err := Reconcile(recorded, "")
	if err != nil {
		t.Fatalf("Reconcile after the change: %v", err)
	}
	if after.ModelReference.Status != ModelReferenceStale ||
		!containsString(after.ModelReference.Diffs, "modelFingerprint") {
		t.Fatalf("the changed model was not reported as stale: %+v", after.ModelReference)
	}
	stale := proposal.qualify(t, modelPath)
	if stale.Status != threeelement.MergeProposalStale {
		t.Fatalf("the proposal over a changed model is not stale: %+v", stale)
	}
	if len(stale.MovedSides) != 1 || stale.MovedSides[0] != threeelement.MergeProposalSideBase {
		t.Fatalf("moved sides = %v, want [%s]", stale.MovedSides, threeelement.MergeProposalSideBase)
	}
}

// A file whose bytes moved but whose structure did not is stale to the draft
// re-matching and current to the proposal. The two checks answer different
// questions, and this test says so, so that a future change which collapses
// the distinction fails here instead of quietly changing what "current" means.
func TestAByteOnlyChangeIsStaleForTheDraftAndCurrentForTheProposal(t *testing.T) {
	modelPath := diagramFixture(t)
	recorded, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram, ModelPath: modelPath})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	proposal := proposalAgainst(t, modelPath)

	// Reformat only: the decoded structure, and therefore the model fingerprint,
	// stays the same while the file's bytes change.
	raw, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]any
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	pretty, err := json.MarshalIndent(source, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelPath, pretty, 0o600); err != nil {
		t.Fatal(err)
	}

	after, err := Reconcile(recorded, "")
	if err != nil {
		t.Fatalf("Reconcile after the reformat: %v", err)
	}
	if after.ModelReference.Status != ModelReferenceStale ||
		!containsString(after.ModelReference.Diffs, "sourceFingerprint") {
		t.Fatalf("the reformat was not reported as a moved source: %+v", after.ModelReference)
	}
	if containsString(after.ModelReference.Diffs, "modelFingerprint") {
		t.Fatalf("the reformat moved the structural fingerprint: %+v", after.ModelReference)
	}

	// The proposal's currentness is a statement about the structure the proposal
	// was computed from, so it is still current. That is why the two answers may
	// not be read as one answer.
	current := proposal.qualify(t, modelPath)
	if current.Status != threeelement.MergeProposalCurrent {
		t.Fatalf("a reformat changed the proposal's version: %+v", current)
	}
}
