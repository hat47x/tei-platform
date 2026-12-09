package sharedacceptance

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"tei/internal/businessprocedure"
	"tei/internal/threeelement"
)

// This file measures the THIRD version space. The parallel-editing design
// (§4.5) names two: the three-element model document's fingerprint and the
// Workspace Source revision. The operational-procedure theme another workstream
// is building (#7965, internal/businessprocedure) carries a third: the
// procedure fixture's digest.
//
// The measured facts, with hand-written expectations:
//
//   - businessprocedure.Fingerprint is a sha256 of the fixture content, stable
//     for equal content and changed by a content change -- but its own doc
//     comment says it is not a Source revision and does not authorize a write;
//   - the review-resolution artifact (the Evidence a mapped candidate carries)
//     has no slot that can hold a procedure fingerprint, so a procedure change
//     cannot be recorded as the base of a review resolution the way a model
//     fingerprint can.
//
// The tests pin those; they do not claim the spaces can never be joined. They
// make joining a deliberate decision instead of an accidental assignment.

// procedureFixture builds the minimal valid procedure fixture used here.
func procedureFixture(action string) businessprocedure.Fixture {
	return businessprocedure.Fixture{
		SchemaVersion: businessprocedure.FixtureSchemaVersion,
		Procedure: businessprocedure.Procedure{
			ID:      "L-01-procedure",
			Trigger: businessprocedure.Trigger{Status: businessprocedure.StatusCandidate},
			Actor:   businessprocedure.Actor{Status: businessprocedure.StatusCandidate},
		},
		Steps: []businessprocedure.Step{{
			ID:          "L-01",
			Action:      action,
			Realization: "application-use",
		}},
	}
}

// The procedure fingerprint is a content digest: equal content gives the same
// digest, a content change gives a different one, and the canonical claim does
// not enter it.
func TestProcedureFingerprintIsAContentDigest(t *testing.T) {
	first := businessprocedure.Fingerprint(procedureFixture("record the application"))
	if !strings.HasPrefix(first, "sha256:") || len(first) != len("sha256:")+64 {
		t.Fatalf("procedure fingerprint = %q, want sha256:<64 hex>", first)
	}
	if again := businessprocedure.Fingerprint(procedureFixture("record the application")); again != first {
		t.Fatalf("the same procedure content gave two digests: %s != %s", again, first)
	}
	if changed := businessprocedure.Fingerprint(procedureFixture("submit the application")); changed == first {
		t.Fatal("a changed procedure content gave the same digest")
	}
	// The Canonical claim is not part of the digest: it describes the claim to
	// be accepted, not the authored document.
	claimed := procedureFixture("record the application")
	claimed.Canonical = true
	if got := businessprocedure.Fingerprint(claimed); got != first {
		t.Fatalf("the canonical claim entered the digest: %s != %s", got, first)
	}
}

// A model fingerprint and a procedure fingerprint are both sha256 digests but
// of different things, so neither substitutes for the other. The shapes being
// equal is exactly why the confusion is possible; the test states it.
func TestProcedureFingerprintIsNotAModelFingerprint(t *testing.T) {
	model := threeelement.NewThreeElementModel("procedure-probe", "Procedure probe")
	modelFingerprint := threeelement.ModelFingerprint(model)
	procedureFingerprint := businessprocedure.Fingerprint(procedureFixture("record the application"))

	if modelFingerprint == procedureFingerprint {
		t.Fatal("a model fingerprint and a procedure fingerprint collided")
	}
	for _, value := range []string{modelFingerprint, procedureFingerprint} {
		if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
			t.Fatalf("a fingerprint is not in the sha256 shape: %q", value)
		}
	}
}

// The review-resolution artifact is the Evidence a mapped candidate carries. It
// records the three revisions, the resolved fingerprint, the correspondence
// declaration, the aggregation and the applied list. It has no slot for a
// procedure fingerprint or a procedure revision, so a procedure change cannot be
// tied to a review resolution the way a model change can.
func TestReviewResolutionArtifactCarriesNoProcedureVersionSlot(t *testing.T) {
	probe := ReviewResolutionArtifact{
		Schema:    reviewResolutionArtifactSchema,
		Revisions: []threeelement.MergeProposalRevision{},
	}
	raw, err := json.Marshal(probe)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(fields))
	for name := range fields {
		got = append(got, name)
	}
	sort.Strings(got)

	// Hand-written expectation: the artifact's field set.
	want := []string{
		"aggregation", "applied", "correspondence", "resolvedFingerprint",
		"revisions", "schema",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("the review-resolution artifact's fields changed:\n got: %v\nwant: %v\n"+
			"If a procedure fingerprint or procedure revision was added, record the "+
			"decision that joins the third version space and update this expectation.",
			got, want)
	}

	// The correspondence declaration is where a caller could try to smuggle a
	// procedure version in. Pin its field set too: it carries exactly the
	// Workspace revision, the base model fingerprint and the verification scope.
	correspondenceRaw, err := json.Marshal(ReviewResolutionCorrespondence{})
	if err != nil {
		t.Fatal(err)
	}
	var correspondenceFields map[string]json.RawMessage
	if err := json.Unmarshal(correspondenceRaw, &correspondenceFields); err != nil {
		t.Fatal(err)
	}
	correspondenceKeys := make([]string, 0, len(correspondenceFields))
	for name := range correspondenceFields {
		correspondenceKeys = append(correspondenceKeys, name)
	}
	sort.Strings(correspondenceKeys)
	wantCorrespondence := []string{"baseFingerprint", "verified", "workspaceRevision"}
	if strings.Join(correspondenceKeys, ",") != strings.Join(wantCorrespondence, ",") {
		t.Fatalf("the correspondence declaration's fields changed:\n got: %v\nwant: %v",
			correspondenceKeys, wantCorrespondence)
	}
}
