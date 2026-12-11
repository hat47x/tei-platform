package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// observationFixture imports one example asset and pins its source digest, like
// `import -out` does before a draft reads it.
func observationFixture(t *testing.T, format, path string) Observation {
	t.Helper()
	raw := exampleFile(t, path)
	importer, err := FindImporter(format)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := importer.Read(raw)
	if err != nil {
		t.Fatalf("import %s: %v", path, err)
	}
	observation.Source = SourcePin{Path: path, SHA256: digestBytes(raw)}
	return observation
}

// The expected categories and candidate IDs are written by hand from the legacy
// CloudFormation template: the draft reuses the importer's mapping and does not
// choose categories itself.
func TestAdoptBuildsCategoryDraftFromCloudFormation(t *testing.T) {
	draft, err := Adopt([]Observation{
		observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json"),
	}, "aws")
	if err != nil {
		t.Fatalf("adopt: %v", err)
	}
	if draft.Schema != adoptionDraftSchema || draft.Target != "aws" {
		t.Fatalf("draft identity: %#v", draft)
	}
	want := []adoptionCategory{
		{Category: "cache", Candidates: []string{"LegacyCache"}},
		{Category: "compute", Candidates: []string{"LegacyService"}},
		{Category: "object", Candidates: []string{"LegacyBucket"}},
		{Category: "relational", Candidates: []string{"LegacyDb"}},
	}
	if !reflect.DeepEqual(draft.Categories, want) {
		t.Fatalf("categories = %#v, want %#v", draft.Categories, want)
	}
	if len(draft.Sources) != 1 || draft.Sources[0].Format != "cloudformation" || draft.Sources[0].SHA256 == "" {
		t.Fatalf("sources = %#v", draft.Sources)
	}
	var hasAttributes, hasUnmapped bool
	for _, code := range draft.UnresolvedCodes {
		if code == "IMPORT_ATTRIBUTES_NOT_COMPARED" {
			hasAttributes = true
		}
		if code == "IMPORT_RESOURCE_TYPE_NOT_MAPPED" {
			hasUnmapped = true
		}
	}
	if !hasAttributes || !hasUnmapped {
		t.Fatalf("unresolved codes = %v", draft.UnresolvedCodes)
	}
	var hasDraftLimit, hasRequirementLimit bool
	for _, item := range draft.NotDerived {
		if item == "draft-is-not-a-plan-or-acceptance" {
			hasDraftLimit = true
		}
		if item == "requirements-not-derived" {
			hasRequirementLimit = true
		}
	}
	if !hasDraftLimit || !hasRequirementLimit {
		t.Fatalf("notDerived = %v", draft.NotDerived)
	}
	// A draft carries no plan and no requirement: those fields are absent in
	// the JSON, not empty values that imply none were needed.
	raw, err := canonicalJSON(draft)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, absent := range []string{"planFingerprint", "requirements", "placements", "targets"} {
		if _, ok := decoded[absent]; ok {
			t.Fatalf("draft contains %q: %s", absent, raw)
		}
	}
}

// Two observations for the same target are unioned by category; the source
// pins and candidate lists are deterministic and path-free.
func TestAdoptUnionsObservationsDeterministically(t *testing.T) {
	observations := []Observation{
		observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json"),
		observationFixture(t, "terraform-state", "existing/terraform/state.json"),
	}
	first, err := Adopt(observations, "aws")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Adopt(observations, "aws")
	if err != nil {
		t.Fatal(err)
	}
	firstRaw, err := canonicalJSON(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := canonicalJSON(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstRaw) != string(secondRaw) {
		t.Fatal("two drafts of the same observations differ")
	}
	if strings.Contains(string(firstRaw), "existing/terraform") {
		t.Fatalf("draft embeds a local path: %s", firstRaw)
	}
	if len(first.Sources) != 2 || first.Sources[0].Format != "cloudformation" || first.Sources[1].Format != "terraform-state" {
		t.Fatalf("sources are not sorted by format: %#v", first.Sources)
	}
}

func TestAdoptRefusals(t *testing.T) {
	valid := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	cases := []struct {
		name string
		obs  []Observation
		tgt  string
		code string
	}{
		{"unknown target", []Observation{valid}, "azure", "ADOPT_TARGET_UNKNOWN"},
		{"no observation", nil, "aws", "ADOPT_NO_OBSERVATION"},
		{"bad schema", []Observation{{Format: "cloudformation", Schema: "other"}}, "aws", "ADOPT_OBSERVATION_UNREADABLE"},
		{"conflicting content under one pin", adoptConflictingContent(t), "aws", "ADOPT_OBSERVATION_CONTENT_CONFLICT"},
		{"missing format", []Observation{{Schema: ObservationSchema}}, "aws", "ADOPT_OBSERVATION_UNREADABLE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Adopt(c.obs, c.tgt)
			refusal, ok := err.(*Refusal)
			if !ok || refusal.Code != c.code {
				t.Fatalf("refusal = %#v, want %s", err, c.code)
			}
		})
	}
}

func TestRunAdoptWritesTheDraft(t *testing.T) {
	observation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	raw, err := canonicalJSON(observation)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	observationPath := dir + "/observation.json"
	if err := writeText(observationPath, string(raw)); err != nil {
		t.Fatal(err)
	}
	outPath := dir + "/draft.json"
	envelope := runAdopt([]string{"-target", "gcp", "-observation", observationPath, "-out", outPath})
	if !envelope.OK {
		t.Fatalf("adopt refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(adoptionResult)
	if !ok {
		t.Fatalf("result is %T", envelope.Result)
	}
	if result.Draft.Target != "gcp" || len(result.Draft.Categories) != 4 {
		t.Fatalf("draft = %#v", result.Draft)
	}
	written, _, err := readSource(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(written, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["schema"] != adoptionDraftSchema {
		t.Fatalf("written schema = %v", decoded["schema"])
	}
}

// The same observation repeated does not grow the candidate set, and the
// source order does not change the output.
func TestAdoptDedupesCandidatesAndIsOrderIndependent(t *testing.T) {
	cloudformation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	terraformState := observationFixture(t, "terraform-state", "existing/terraform/state.json")
	once, err := Adopt([]Observation{cloudformation}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Adopt([]Observation{cloudformation, cloudformation}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	onceRaw, _ := canonicalJSON(once)
	twiceRaw, _ := canonicalJSON(twice)
	if string(onceRaw) != string(twiceRaw) {
		t.Fatalf("a repeated observation changed the draft:\n%s\n%s", onceRaw, twiceRaw)
	}
	first, err := Adopt([]Observation{cloudformation, terraformState}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Adopt([]Observation{terraformState, cloudformation}, "aws")
	if err != nil {
		t.Fatal(err)
	}
	firstRaw, _ := canonicalJSON(first)
	secondRaw, _ := canonicalJSON(second)
	if string(firstRaw) != string(secondRaw) {
		t.Fatalf("observation order changed the draft:\n%s\n%s", firstRaw, secondRaw)
	}
}

// The same source pin must describe the same observations: a different asset
// count is inconsistent input, not a first-wins ordering choice.
func TestAdoptRefusesConflictingSourcePin(t *testing.T) {
	observation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	conflicting := observation
	conflicting.Assets = append(conflicting.Assets, Asset{ID: "extra", Type: "extra"})
	_, err := Adopt([]Observation{observation, conflicting}, "aws")
	refusal, ok := err.(*Refusal)
	// The content check runs first: a different asset set under one pin is
	// both a count conflict and a content conflict, and the content refusal
	// names the same fact without implying a first-wins choice.
	if !ok || (refusal.Code != "ADOPT_OBSERVATION_CONFLICTING_PIN" && refusal.Code != "ADOPT_OBSERVATION_CONTENT_CONFLICT") {
		t.Fatalf("refusal = %#v", err)
	}
}

// adoptConflictingContent builds two observations that share a pin but carry
// different asset content with the same asset count.
func adoptConflictingContent(t *testing.T) []Observation {
	t.Helper()
	observation := observationFixture(t, "cloudformation", "existing/cloudformation/legacy.template.json")
	conflicting := observation
	conflicting.Assets = append([]Asset{}, observation.Assets[:len(observation.Assets)-1]...)
	conflicting.Assets = append(conflicting.Assets, Asset{ID: "replaced", Type: "replaced"})
	return []Observation{observation, conflicting}
}
