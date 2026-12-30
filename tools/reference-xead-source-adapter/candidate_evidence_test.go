package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"tei/tools/internal/rmtevidence"
)

func TestBuildTranscriptionCandidateEvidenceForKnownMappedNode(t *testing.T) {
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Table ID="private-table"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := BuildTranscriptionCandidateEvidence(
		FormatXead,
		doc,
		classificationContractFixture(),
		2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.MappingStatus != rmtevidence.MappingMapped ||
		!evidence.SourceConstructKnown ||
		evidence.SourceConstruct != "Table" ||
		evidence.Extension != "reference.xead.relational-semantics" {
		t.Fatalf("evidence=%+v", evidence)
	}
	if evidence.SourceToken != sourceNodeToken(doc.ArtifactSHA256, 2) {
		t.Fatalf("source token=%q", evidence.SourceToken)
	}
	if evidence.SourceArtifactDigest != "sha256:"+doc.ArtifactSHA256 {
		t.Fatalf("source artifact=%q", evidence.SourceArtifactDigest)
	}
}

func TestBuildTranscriptionCandidateEvidenceRedactsUnknownConstructName(t *testing.T) {
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><PrivateBusinessThing Secret="private-value"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := BuildTranscriptionCandidateEvidence(
		FormatXead,
		doc,
		classificationContractFixture(),
		2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.SourceConstructKnown || evidence.SourceConstruct != "" || evidence.MappingStatus != rmtevidence.MappingUnmapped {
		t.Fatalf("unknown construct was promoted: %+v", evidence)
	}
	encoded, err := rmtevidence.CanonicalBytes(evidence)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"PrivateBusinessThing", "Secret", "private-value"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("RMT Evidence leaked %q: %s", forbidden, encoded)
		}
	}
}

func TestBuildTranscriptionCandidateEvidenceDoesNotPromoteNamespacedLookalike(t *testing.T) {
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2" xmlns:x="urn:private"><x:Table ID="private"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := BuildTranscriptionCandidateEvidence(
		FormatXead,
		doc,
		classificationContractFixture(),
		2,
	)
	if err != nil {
		t.Fatal(err)
	}
	if evidence.SourceConstructKnown || evidence.SourceConstruct != "" ||
		evidence.MappingStatus != rmtevidence.MappingUnmapped ||
		evidence.Extension != "" {
		t.Fatalf("namespaced lookalike was promoted: %+v", evidence)
	}
}

func TestBuildTranscriptionCandidateEvidenceRejectsUnsupportedSourceProfile(t *testing.T) {
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="9.9"><Table/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildTranscriptionCandidateEvidence(
		FormatXead,
		doc,
		classificationContractFixture(),
		2,
	); err == nil || !strings.Contains(err.Error(), "not supported") {
		t.Fatalf("unsupported source profile was accepted: %v", err)
	}
}

func TestBuildTranscriptionCandidateEvidenceRejectsInvalidOrdinal(t *testing.T) {
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Table/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildTranscriptionCandidateEvidence(
		FormatXead,
		doc,
		classificationContractFixture(),
		0,
	); err == nil || !strings.Contains(err.Error(), "ordinal") {
		t.Fatalf("invalid source ordinal was accepted: %v", err)
	}
}

func TestVerifyTranscriptionCandidateEvidenceRejectsSourceOrContractDrift(t *testing.T) {
	contract := classificationContractFixture()
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Table ID="a"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := BuildTranscriptionCandidateEvidence(FormatXead, doc, contract, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, doc, contract, recorded); err != nil {
		t.Fatalf("current Evidence did not replay: %v", err)
	}

	changedSource, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Table ID="b"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, changedSource, contract, recorded); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("source drift was accepted: %v", err)
	}

	changedContract := append([]byte(nil), contract...)
	changedContract = append(changedContract, ' ')
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, doc, changedContract, recorded); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("mapping contract drift was accepted: %v", err)
	}
}

func TestVerifyTranscriptionCandidateEvidenceResolvesRecordedTokenWithoutOrdinal(t *testing.T) {
	contract := classificationContractFixture()
	doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Table ID="a"/><Table ID="b"/></System>`))
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := BuildTranscriptionCandidateEvidence(FormatXead, doc, contract, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, doc, contract, recorded); err != nil {
		t.Fatalf("Evidence could not be replayed from its own source token: %v", err)
	}

	recorded.SourceToken = "sha256:" + strings.Repeat("f", 64)
	recorded, err = rmtevidence.Prepare(recorded)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyTranscriptionCandidateEvidence(FormatXead, doc, contract, recorded); err == nil ||
		!strings.Contains(err.Error(), "does not resolve") {
		t.Fatalf("nonexistent source token was accepted: %v", err)
	}
}

// Only a Relationship that states a condition carries the limit (#9461). The
// text of the condition stays in the Source, and all other evidence is the same
// as without the limit.
func TestBuildTranscriptionCandidateEvidenceMarksAConditionalRelationship(t *testing.T) {
	contract := []byte(`{"sourceProfiles":{"xead":{"rootKind":"System","supportedFormatVersions":["1.2"]}},"constructMappings":{"xead":{
		"Relationship":{"classification":["unresolved"],"extension":"reference.xead.relational-semantics","authorityLimits":["synthetic-example-only"]},
		"Table":{"classification":["unresolved"],"extension":"reference.xead.relational-semantics","authorityLimits":["synthetic-example-only"]}}}}`)
	for _, tc := range []struct {
		name, element string
		marked        bool
	}{
		{"no attribute", `<Relationship ID="R"/>`, false},
		{"empty", `<Relationship ID="R" ExistWhen1="" ExistWhen2=""/>`, false},
		{"white space", `<Relationship ID="R" ExistWhen1=" &#9;" ExistWhen2="&#10;"/>`, false},
		{"foreign attribute", `<Relationship xmlns:x="urn:x" ID="R" x:ExistWhen1="SENTINEL"/>`, false},
		{"other construct", `<Table ID="T" ExistWhen1="SENTINEL"/>`, false},
		{"first", `<Relationship ID="R" ExistWhen1="SENTINEL" ExistWhen2=""/>`, true},
		{"second", `<Relationship ID="R" ExistWhen1="" ExistWhen2="SENTINEL"/>`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2">`+tc.element+`</System>`))
			if err != nil {
				t.Fatal(err)
			}
			evidence, err := BuildTranscriptionCandidateEvidence(FormatXead, doc, contract, 2)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(evidence)
			if err != nil || strings.Contains(string(encoded), "SENTINEL") {
				t.Fatalf("the evidence holds a Source value: err=%v %s", err, encoded)
			}

			unmarked := evidence
			unmarked.AuthorityLimits = append([]string{"synthetic-example-only"}, rmtevidence.RequiredAuthorityLimits...)
			if unmarked, err = rmtevidence.Prepare(unmarked); err != nil {
				t.Fatal(err)
			}
			if got := !slices.Equal(evidence.AuthorityLimits, unmarked.AuthorityLimits); got != tc.marked {
				t.Fatalf("limits=%v, want the condition marked: %v", evidence.AuthorityLimits, tc.marked)
			}
			if tc.marked && !slices.Contains(evidence.AuthorityLimits, "conditional-prose-is-not-executable-constraint") {
				t.Fatalf("limits=%v", evidence.AuthorityLimits)
			}
			// Evidence without the limit, whether old or edited, still decodes,
			// but no longer matches a Source that states a condition.
			err = VerifyTranscriptionCandidateEvidence(FormatXead, doc, contract, unmarked)
			if refused := err != nil; refused != tc.marked {
				t.Fatalf("evidence without the limit: err=%v, want refused: %v", err, tc.marked)
			}
		})
	}
}

// The contract also decides whether the limit is there (#9461): one that names
// it keeps it without a condition, and one that does not map Relationship gives
// unmapped evidence without it.
func TestConditionalRelationshipLimitDependsOnTheContract(t *testing.T) {
	const limit = "conditional-prose-is-not-executable-constraint"
	for _, tc := range []struct {
		name, mapping, condition string
		status                   rmtevidence.MappingStatus
		limited                  bool
	}{
		{"named by the contract", `"Relationship":{"classification":["unresolved"],"extension":"reference.xead.relational-semantics","authorityLimits":["` + limit + `"]}`, "", rmtevidence.MappingMapped, true},
		{"not mapped", `"Table":{"classification":["unresolved"]}`, "SENTINEL", rmtevidence.MappingUnmapped, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := []byte(`{"sourceProfiles":{"xead":{"rootKind":"System","supportedFormatVersions":["1.2"]}},"constructMappings":{"xead":{` + tc.mapping + `}}}`)
			doc, err := Observe(FormatXead, []byte(`<System FormatVersion="1.2"><Relationship ID="R" ExistWhen1="`+tc.condition+`"/></System>`))
			if err != nil {
				t.Fatal(err)
			}
			evidence, err := BuildTranscriptionCandidateEvidence(FormatXead, doc, contract, 2)
			if err != nil {
				t.Fatal(err)
			}
			if evidence.MappingStatus != tc.status || slices.Contains(evidence.AuthorityLimits, limit) != tc.limited {
				t.Fatalf("evidence=%+v, want status %s and the limit: %v", evidence, tc.status, tc.limited)
			}
		})
	}
}
