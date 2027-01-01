package main

import (
	"os"
	"slices"
	"testing"
)

// The fixture registers one source as one assertion and its copies as Evidence
// refs, and links each claim to the grounds it uses through dependencies.
func groundsFixture(t *testing.T) (Corpus, ContextQuery) {
	t.Helper()
	return readGrounds[Corpus](t, "grounds-fixture-v0.json"), readGrounds[ContextQuery](t, "grounds-context.json")
}

func readGrounds[T any](t *testing.T, name string) T {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	value, err := decodeStrict[T](raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func evaluateGrounds(t *testing.T, corpus Corpus, context ContextQuery) Projection {
	t.Helper()
	projection, err := evaluateCorpus(corpus, context)
	if err != nil {
		t.Fatal(err)
	}
	return projection
}

func wantUse(t *testing.T, projection Projection, id, use, reason string) {
	t.Helper()
	got := assessmentByID(t, projection, id)
	if got.UseState != use || (reason != "" && !hasReason(got, reason)) {
		t.Errorf("%s: use=%s reasons=%v, want %s / %s", id, got.UseState, got.Reasons, use, reason)
	}
}

func TestGroundsKeepConflictConditionCorrectionAndMissingGroundVisible(t *testing.T) {
	corpus, context := groundsFixture(t)
	projection := evaluateGrounds(t, corpus, context)

	wantUse(t, projection, "observation-a", "review-required", "CONFLICT_PRESENT")
	wantUse(t, projection, "observation-opposite", "review-required", "CONFLICT_PRESENT")
	wantUse(t, projection, "observation-other-condition", "blocked", "CONTEXT_INCOMPATIBLE")
	wantUse(t, projection, "ground-old", "blocked", "ASSERTION_SUPERSEDED")
	wantUse(t, projection, "ground-corrected", "candidate-only", "ASSERTION_UNREVIEWED")
	wantUse(t, projection, "claim-without-ground", "candidate-only", "ASSERTION_UNREVIEWED")
}

func TestCopiesOfOneSourceDoNotStrengthenAnObservation(t *testing.T) {
	corpus, context := groundsFixture(t)
	evidenceProbeAssertion(t, &corpus, "observation-opposite").ConflictsWith = nil
	observation := evidenceProbeAssertion(t, &corpus, "observation-a")
	observation.ReviewEvents = nil // an unreviewed observation is what copies could wrongly promote
	projection := evaluateGrounds(t, corpus, context)
	wantUse(t, projection, "observation-a", "candidate-only", "ASSERTION_UNREVIEWED")
	three := assessmentByID(t, projection, "observation-a")

	if len(observation.Evidence) != 3 {
		t.Fatalf("fixture has %d copies, want 3", len(observation.Evidence))
	}
	observation.Evidence = observation.Evidence[:1]
	one := assessmentByID(t, evaluateGrounds(t, corpus, context), "observation-a")

	if one.UseState != three.UseState || one.ConfirmationState != three.ConfirmationState || !slices.Equal(one.Reasons, three.Reasons) {
		t.Errorf("one copy=%+v three copies=%+v", one, three)
	}
}

// A correction does not inherit the conflict: it has to be declared again.
func TestCorrectionKeepsAConflictOnlyWhenItIsDeclaredAgain(t *testing.T) {
	corpus, context := groundsFixture(t)
	corrected := *evidenceProbeAssertion(t, &corpus, "observation-a")
	corrected.ID, corrected.ReviewEvents, corrected.Supersedes = "observation-a-corrected", nil, []string{"observation-a"}
	corpus.Assertions = append(corpus.Assertions, corrected)
	wantUse(t, evaluateGrounds(t, corpus, context), "observation-opposite", "premise", "")

	evidenceProbeAssertion(t, &corpus, corrected.ID).ConflictsWith = []string{"observation-opposite"}
	projection := evaluateGrounds(t, corpus, context)
	wantUse(t, projection, "observation-opposite", "review-required", "CONFLICT_PRESENT")
	wantUse(t, projection, corrected.ID, "review-required", "CONFLICT_PRESENT")
}

func claimsToRevisit(projection Projection) []string {
	var out []string
	for _, issue := range projection.Health.Issues {
		out = append(out, issue.Consumer+"<-"+issue.AssertionID)
	}
	return out
}

func TestCorrectedGroundNamesTheClaimThatUsesIt(t *testing.T) {
	corpus, context := groundsFixture(t)
	want := []string{"claim:buffer-size<-ground-old", "claim:daily-plan<-observation-a"}
	if got := claimsToRevisit(evaluateGrounds(t, corpus, context)); !slices.Equal(got, want) {
		t.Errorf("claims to revisit = %v, want %v", got, want)
	}

	// Without the correction the same claim is not listed.
	evidenceProbeAssertion(t, &corpus, "ground-corrected").Supersedes = nil
	if got := claimsToRevisit(evaluateGrounds(t, corpus, context)); !slices.Equal(got, want[1:]) {
		t.Errorf("claims to revisit before correction = %v, want %v", got, want[1:])
	}
}

func TestConfirmedCorrectionIsUsableButTheClaimStaysListed(t *testing.T) {
	corpus, context := groundsFixture(t)
	corrected := evidenceProbeAssertion(t, &corpus, "ground-corrected")
	review := evidenceProbeAssertion(t, &corpus, "ground-old").ReviewEvents[0]
	review.ID, review.MeaningFingerprint, review.Evidence = "review-ground-corrected", corrected.MeaningFingerprint, corrected.Evidence
	corrected.ReviewEvents = []ReviewEvent{review}

	projection := evaluateGrounds(t, corpus, context)
	wantUse(t, projection, "ground-corrected", "premise", "")
	if got := claimsToRevisit(projection); !slices.Contains(got, "claim:buffer-size<-ground-old") {
		t.Errorf("claims to revisit = %v, want claim:buffer-size until it is moved to the corrected ground", got)
	}
}

// Known limit: only the direct user of a corrected ground is listed. A claim that
// rests on that claim is not.
func TestCorrectedGroundDoesNotReachClaimsFurtherUp(t *testing.T) {
	corpus, context := groundsFixture(t)
	middle := *evidenceProbeAssertion(t, &corpus, "ground-old")
	middle.ID = "claim:buffer-size"
	corpus.Assertions = append(corpus.Assertions, middle)
	corpus.Dependencies = append(corpus.Dependencies, Dependency{AssertionID: middle.ID, Consumer: "claim:shift-plan", Criticality: CriticalityCritical})

	projection := evaluateGrounds(t, corpus, context)
	wantUse(t, projection, middle.ID, "premise", "")
	if got, want := claimsToRevisit(projection), []string{"claim:buffer-size<-ground-old", "claim:daily-plan<-observation-a"}; !slices.Equal(got, want) {
		t.Errorf("claims to revisit = %v, want %v", got, want)
	}
}

// Known limit: overwriting Evidence in place is not noticed. A correction has to
// be registered as a new assertion that supersedes the old one.
func TestOverwritingEvidenceInPlaceDoesNotReopenAConfirmedGround(t *testing.T) {
	corpus, context := groundsFixture(t)
	evidenceProbeAssertion(t, &corpus, "ground-corrected").Supersedes = nil
	ground := evidenceProbeAssertion(t, &corpus, "ground-old")
	ground.Evidence[0].Fingerprint = "sha256:" + "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	wantUse(t, evaluateGrounds(t, corpus, context), "ground-old", "premise", "")
}

// Known limit: a human confirmation without any Evidence is still a premise.
func TestConfirmedClaimWithoutEvidenceIsStillAPremise(t *testing.T) {
	corpus, context := groundsFixture(t)
	evidenceProbeAssertion(t, &corpus, "ground-corrected").Supersedes = nil
	ground := evidenceProbeAssertion(t, &corpus, "ground-old")
	ground.Evidence, ground.ReviewEvents[0].Evidence = nil, nil
	wantUse(t, evaluateGrounds(t, corpus, context), "ground-old", "premise", "")
}
