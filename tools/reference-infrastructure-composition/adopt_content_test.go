package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// M-02残余: two observations with the same format+digest pin and the same
// asset count but different content were silently merged. The draft now
// records the content digest of each observation's assets so a conflicting
// content under one pin is refused instead of mixed.
func TestAdoptRefusesSamePinSameCountDifferentContent(t *testing.T) {
	first := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	second := first
	// Same pin (format+digest), same count, different asset content.
	second.Assets = append([]Asset{}, first.Assets[:len(first.Assets)-1]...)
	second.Assets = append(second.Assets, Asset{ID: "replaced", Type: "replaced"})
	_, err := Adopt([]Observation{first, second}, "aws")
	refusal, ok := err.(*Refusal)
	if !ok || refusal.Code != "ADOPT_OBSERVATION_CONTENT_CONFLICT" {
		t.Fatalf("refusal = %#v, want ADOPT_OBSERVATION_CONTENT_CONFLICT", err)
	}
}

// Observations whose content digests agree still merge, and identical
// observations do not grow the candidate set.
func TestAdoptAcceptsContentMatchingObservations(t *testing.T) {
	cloudformation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	terraformState := observationFixture(t, "terraform-state", "existing/terraform/state.json")
	same := cloudformation
	if _, err := Adopt([]Observation{cloudformation, same}, "aws"); err != nil {
		t.Fatalf("identical observations were refused: %v", err)
	}
	if _, err := Adopt([]Observation{cloudformation, terraformState}, "aws"); err != nil {
		t.Fatalf("different-source observations were refused: %v", err)
	}
}

// observationContentDigest is the normalization the draft compares: canonical
// JSON of the asset list. A reordered observation with the same assets is the
// same content; a different asset set is not.
func TestObservationContentDigestNormalization(t *testing.T) {
	observation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	digest, err := observationContentDigest(observation)
	if err != nil {
		t.Fatal(err)
	}
	if digest == "" || !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		t.Fatalf("digest shape: %q", digest)
	}
	reordered := observation
	reordered.Assets = append([]Asset{}, observation.Assets[1:]...)
	reordered.Assets = append(reordered.Assets, observation.Assets[0])
	reorderedDigest, err := observationContentDigest(reordered)
	if err != nil {
		t.Fatal(err)
	}
	if reorderedDigest != digest {
		t.Fatalf("asset order changed the content digest: %s vs %s", digest, reorderedDigest)
	}
	modified := observation
	modified.Assets = append([]Asset{}, observation.Assets[:len(observation.Assets)-1]...)
	modified.Assets = append(modified.Assets, Asset{ID: "other", Type: "other", Category: "compute"})
	modifiedDigest, err := observationContentDigest(modified)
	if err != nil {
		t.Fatal(err)
	}
	if modifiedDigest == digest {
		t.Fatal("a different asset set produced the same content digest")
	}
	var decoded map[string]any
	raw, err := canonicalJSON(observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
}
