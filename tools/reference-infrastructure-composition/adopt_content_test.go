package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// M-02残余: two observations with the same format+digest pin and the same
// asset count but different content were silently merged. Adopt compares a
// content digest internally so conflicting assets or diagnostics under one pin
// are refused instead of mixed; the draft does not publish that digest.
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

// observationContentDigest compares canonical JSON of assets and diagnostics.
// Reordered content agrees; a different asset set does not.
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
	// Multiplicity belongs to the reported content, even if the candidate
	// display deduplicates IDs. Keep the input slice untouched as well.
	duplicate := observation
	duplicate.Assets = append(append([]Asset{}, observation.Assets...), observation.Assets[0])
	duplicateDigest, err := observationContentDigest(duplicate)
	if err != nil {
		t.Fatal(err)
	}
	if duplicateDigest == digest {
		t.Fatal("adding a duplicate asset did not change the content digest")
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

func TestAdoptRejectsAmbiguousTupleAndDiagnosticChanges(t *testing.T) {
	first := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	first.Assets = []Asset{{ID: "a\x1fb", Type: "c", Category: "object", Origin: "native"}}
	first.Unresolved = []Unresolved{{Code: "code", Subject: "subject", Reason: "reason"}}
	cases := []struct {
		name   string
		change func(*Observation)
	}{
		{"delimiter", func(o *Observation) { o.Assets[0].ID, o.Assets[0].Type = "a", "b\x1fc" }},
		{"origin", func(o *Observation) { o.Assets[0].Origin = "other" }},
		{"diagnostic code", func(o *Observation) { o.Unresolved[0].Code = "other" }},
		{"diagnostic subject", func(o *Observation) { o.Unresolved[0].Subject = "other" }},
		{"diagnostic reason", func(o *Observation) { o.Unresolved[0].Reason = "other" }},
		{"diagnostic multiplicity", func(o *Observation) { o.Unresolved = append(o.Unresolved, o.Unresolved[0]) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			second := first
			second.Assets = append([]Asset{}, first.Assets...)
			second.Unresolved = append([]Unresolved{}, first.Unresolved...)
			tc.change(&second)
			for _, inputs := range [][]Observation{{first, second}, {second, first}} {
				draft, err := Adopt(inputs, "aws")
				if !reflect.DeepEqual(draft, adoptionDraft{}) {
					t.Fatalf("conflicting input returned a partial draft: %#v", draft)
				}
				refusal, ok := err.(*Refusal)
				if !ok || refusal.Code != "ADOPT_OBSERVATION_CONTENT_CONFLICT" {
					t.Fatalf("refusal = %#v, want content conflict", err)
				}
			}
		})
	}
}

func TestAdoptRejectsMissingAndMalformedSourceDigest(t *testing.T) {
	for _, pin := range []string{"", "sha256:short", "sha256:" + strings.Repeat("z", 64), "sha256:" + strings.Repeat("A", 64)} {
		observation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
		observation.Source.SHA256 = pin
		_, err := Adopt([]Observation{observation}, "aws")
		refusal, ok := err.(*Refusal)
		if !ok || refusal.Code != "ADOPT_OBSERVATION_UNREADABLE" {
			t.Fatalf("pin %q refusal = %#v", pin, err)
		}
	}
}

func TestAdoptAcceptsReorderedDiagnosticsAndMovedSource(t *testing.T) {
	first := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	first.Unresolved = []Unresolved{
		{Code: "A", Subject: "one", Reason: "one"},
		{Code: "B", Subject: "two", Reason: "two"},
	}
	second := first
	second.Source.Path = "moved.template.json"
	second.Unresolved = []Unresolved{first.Unresolved[1], first.Unresolved[0]}
	one, err := Adopt([]Observation{first}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	two, err := Adopt([]Observation{second, first}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	a, err := canonicalJSON(one)
	if err != nil {
		t.Fatal(err)
	}
	b, err := canonicalJSON(two)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("moving a source or reordering its diagnostics changed the draft")
	}
}
