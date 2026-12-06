package threeelement

import (
	"strings"
	"testing"
)

// This file pins the currentness qualification of a merge proposal against
// expected values written here by hand. The expectations state which side
// moved and what the verdict says; they are not read back from the
// implementation, so a rule that names the wrong side or reports a moved
// version as current fails here.
//
// The situation is the one the parallel-editing design names: a proposal is
// computed, somebody edits one of the three inputs afterwards, and the holder
// of the proposal has to learn that it no longer stands on the files on disk.

func currentnessFixture(name string, data ...DataElement) ThreeElementModel {
	return mergeFixture(withData(data...))
}

// proposalFor builds a proposal from three models, the way a caller would.
func proposalFor(t *testing.T, base, ours, theirs ThreeElementModel) MergeResult {
	t.Helper()
	proposal := MergeModels(base, ours, theirs)
	if proposal.SchemaVersion == "" {
		t.Fatalf("the merge produced no proposal")
	}
	return proposal
}

// The proposal records the three versions it was computed from, so a reader
// with the proposal alone can say which files it stands on.
func TestMergeProposalRecordsTheThreeInputVersions(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))

	proposal := proposalFor(t, base, ours, theirs)

	if len(proposal.Revisions) != 3 {
		t.Fatalf("the proposal records %d versions, want 3", len(proposal.Revisions))
	}
	for i, side := range []string{MergeProposalSideBase, MergeProposalSideOurs, MergeProposalSideTheirs} {
		if proposal.Revisions[i].Side != side {
			t.Errorf("version %d is side %q, want %q", i, proposal.Revisions[i].Side, side)
		}
	}
	if proposal.Revisions[0].Fingerprint != ModelFingerprint(base) {
		t.Errorf("the recorded base fingerprint is not the base's fingerprint")
	}
	if proposal.Revisions[1].Fingerprint != ModelFingerprint(ours) {
		t.Errorf("the recorded ours fingerprint is not ours' fingerprint")
	}
	if proposal.Revisions[2].Fingerprint != ModelFingerprint(theirs) {
		t.Errorf("the recorded theirs fingerprint is not theirs' fingerprint")
	}
}

// The ordinary case: nothing moved, so the proposal is current and no side is
// named as moved.
func TestQualifyMergeProposalReportsACurrentProposal(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)

	verdict, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err != nil {
		t.Fatalf("the qualification refused a proposal that had not moved: %v", err)
	}
	if verdict.Status != MergeProposalCurrent {
		t.Errorf("status = %q, want %q", verdict.Status, MergeProposalCurrent)
	}
	if len(verdict.MovedSides) != 0 {
		t.Errorf("moved sides = %v, want none", verdict.MovedSides)
	}
	if len(verdict.Recorded) != 3 || len(verdict.Observed) != 3 {
		t.Fatalf("the verdict reports %d recorded and %d observed versions, want 3 and 3",
			len(verdict.Recorded), len(verdict.Observed))
	}
	for i, side := range MergeProposalSides() {
		if verdict.Recorded[i].Side != side || verdict.Observed[i].Side != side {
			t.Errorf("version %d is not the %s side in the fixed order", i, side)
		}
		if verdict.Recorded[i].Fingerprint != verdict.Observed[i].Fingerprint {
			t.Errorf("the %s side is reported as different while the verdict says current", side)
		}
	}
}

// A side that moved after the proposal was computed makes the proposal stale,
// and the verdict names that side. This is the case the check exists for: the
// proposal still looks complete, and only the versions tell the difference.
func TestQualifyMergeProposalReportsTheSideThatMoved(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)

	movedBase := currentnessFixture("base", dataElement("order", "Order (moved)"))
	movedOurs := currentnessFixture("base", dataElement("order", "Order (ours, moved)"))
	movedTheirs := currentnessFixture("base", dataElement("order", "Order (moved)"))

	for _, tc := range []struct {
		name      string
		base      ThreeElementModel
		ours      ThreeElementModel
		theirs    ThreeElementModel
		wantMoved []string
	}{
		{"base moved", movedBase, ours, theirs, []string{MergeProposalSideBase}},
		{"ours moved", base, movedOurs, theirs, []string{MergeProposalSideOurs}},
		{"theirs moved", base, ours, movedTheirs, []string{MergeProposalSideTheirs}},
		{"base and ours moved", movedBase, movedOurs, theirs,
			[]string{MergeProposalSideBase, MergeProposalSideOurs}},
		{"all three moved", movedBase, movedOurs, movedTheirs,
			[]string{MergeProposalSideBase, MergeProposalSideOurs, MergeProposalSideTheirs}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verdict, err := QualifyMergeProposal(proposal, tc.base, tc.ours, tc.theirs)
			if err != nil {
				t.Fatalf("the qualification refused the proposal: %v", err)
			}
			if verdict.Status != MergeProposalStale {
				t.Errorf("status = %q, want %q", verdict.Status, MergeProposalStale)
			}
			if len(verdict.MovedSides) != len(tc.wantMoved) {
				t.Fatalf("moved sides = %v, want %v", verdict.MovedSides, tc.wantMoved)
			}
			for i, side := range tc.wantMoved {
				if verdict.MovedSides[i] != side {
					t.Errorf("moved side %d = %q, want %q", i, verdict.MovedSides[i], side)
				}
			}
		})
	}
}

// A proposal that records no version cannot be judged: without the three
// fingerprints there is no way to say which side moved, so the check refuses
// instead of reporting a verdict it cannot support.
func TestQualifyMergeProposalRefusesAProposalWithoutVersions(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))

	proposal := proposalFor(t, base, ours, theirs)
	proposal.Revisions = nil

	_, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err == nil {
		t.Fatalf("a proposal without versions was judged")
	}
	if !strings.Contains(err.Error(), "does not record") {
		t.Errorf("the refusal does not say what is missing: %v", err)
	}
}

// A proposal that records only some of the sides is refused too, and the
// refusal names the side that is missing.
func TestQualifyMergeProposalRefusesAPartialVersionRecord(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)
	proposal.Revisions = proposal.Revisions[:2]

	_, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err == nil {
		t.Fatalf("a proposal with a missing side was judged")
	}
	if !strings.Contains(err.Error(), MergeProposalSideTheirs) {
		t.Errorf("the refusal does not name the missing side: %v", err)
	}
}

// A recorded side without a fingerprint is no version either.
func TestQualifyMergeProposalRefusesAVersionWithoutAFingerprint(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)
	proposal.Revisions[1].Fingerprint = ""

	_, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err == nil {
		t.Fatalf("a proposal with an empty fingerprint was judged")
	}
	if !strings.Contains(err.Error(), "no fingerprint") {
		t.Errorf("the refusal does not say what is missing: %v", err)
	}
}

// A side name outside the closed set is refused: a reader cannot map it to a
// version, so it would be silently ignored otherwise.
func TestQualifyMergeProposalRefusesAnUnknownSide(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)
	proposal.Revisions[0].Side = "ancestor"

	_, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err == nil {
		t.Fatalf("a proposal with an unknown side was judged")
	}
	if !strings.Contains(err.Error(), "unknown side") {
		t.Errorf("the refusal does not say what is wrong: %v", err)
	}
}

// The check reads: it changes neither the inputs nor the proposal.
func TestQualifyMergeProposalChangesNothing(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)

	baseBefore := ModelFingerprint(base)
	oursBefore := ModelFingerprint(ours)
	theirsBefore := ModelFingerprint(theirs)
	revisionsBefore := len(proposal.Revisions)

	if _, err := QualifyMergeProposal(proposal, base, ours, theirs); err != nil {
		t.Fatalf("the qualification refused the proposal: %v", err)
	}

	if ModelFingerprint(base) != baseBefore {
		t.Errorf("the base was changed by the check")
	}
	if ModelFingerprint(ours) != oursBefore {
		t.Errorf("ours was changed by the check")
	}
	if ModelFingerprint(theirs) != theirsBefore {
		t.Errorf("theirs was changed by the check")
	}
	if len(proposal.Revisions) != revisionsBefore {
		t.Errorf("the proposal's version record was changed by the check")
	}
}

// The fingerprint is a digest of structural content. A model whose observation
// fields differ is the same version, so the proposal stays current. This is
// the boundary the fingerprint contract draws, and the verdict follows it.
func TestQualifyMergeProposalTreatsObservationOnlyChangesAsTheSameVersion(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)

	recomputed := currentnessFixture("base", dataElement("order", "Order"))
	recomputed.Diagnostics = []Diagnostic{{
		Severity: SeverityError,
		Code:     "PROBE",
		Message:  "an observation that the fingerprint does not cover",
	}}

	verdict, err := QualifyMergeProposal(proposal, recomputed, ours, theirs)
	if err != nil {
		t.Fatalf("the qualification refused the proposal: %v", err)
	}
	if verdict.Status != MergeProposalCurrent {
		t.Errorf("status = %q, want %q: an observation-only change is not a new version",
			verdict.Status, MergeProposalCurrent)
	}
}

// The verdict names the contract it answers with, so a reader can tell it apart
// from the merge result it reads.
func TestQualifyMergeProposalNamesItsContract(t *testing.T) {
	base := currentnessFixture("base", dataElement("order", "Order"))
	ours := currentnessFixture("base", dataElement("order", "Order (ours)"))
	theirs := currentnessFixture("base", dataElement("order", "Order"))
	proposal := proposalFor(t, base, ours, theirs)

	verdict, err := QualifyMergeProposal(proposal, base, ours, theirs)
	if err != nil {
		t.Fatalf("the qualification refused the proposal: %v", err)
	}
	if verdict.SchemaVersion != "tei.three-element.merge-proposal-currentness/v0" {
		t.Errorf("schemaVersion = %q, want %q",
			verdict.SchemaVersion, "tei.three-element.merge-proposal-currentness/v0")
	}
}

// The vocabularies are closed sets, and a verdict only uses their values.
func TestMergeProposalVocabulariesAreClosed(t *testing.T) {
	statuses := MergeProposalStatuses()
	if len(statuses) != 2 {
		t.Fatalf("the status vocabulary has %d values, want 2", len(statuses))
	}
	seen := map[string]bool{}
	for _, status := range statuses {
		if seen[status] {
			t.Errorf("status %q is listed twice", status)
		}
		seen[status] = true
	}
	for _, status := range []string{MergeProposalCurrent, MergeProposalStale} {
		if !seen[status] {
			t.Errorf("status %q is not in the vocabulary", status)
		}
	}

	sides := MergeProposalSides()
	if len(sides) != 3 {
		t.Fatalf("the side vocabulary has %d values, want 3", len(sides))
	}
	wantSides := []string{MergeProposalSideBase, MergeProposalSideOurs, MergeProposalSideTheirs}
	for i, side := range wantSides {
		if sides[i] != side {
			t.Errorf("side %d = %q, want %q", i, sides[i], side)
		}
	}
}
