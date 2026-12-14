package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/adoption"
	"tei/internal/reacandidate"
)

// The analyzer candidates in this file are written by hand. They are the
// analyzer's output, not something the attachment under test produced, and the
// expected rows below are written from those bytes by hand as well: no
// expectation here is copied from a report the implementation emitted.

// observedLegacySystemTables is the catalog of a small existing system: one
// table TEI already models and two it has never touched.
const observedLegacySystemTables = `{
  "database": "sales_core",
  "tables": [
    {"schema": "public", "name": "customers", "kind": "table",
     "columns": [
       {"name": "customer_id", "physicalType": "int8", "nullable": false, "ordinal": 1},
       {"name": "customer_name", "physicalType": "varchar", "nullable": false, "ordinal": 2}
     ],
     "primaryKey": ["customer_id"]},
    {"schema": "public", "name": "order_lines", "kind": "table",
     "columns": [{"name": "line_id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["line_id"]},
    {"schema": "public", "name": "shipping_notes", "kind": "table",
     "columns": [{"name": "note_id", "physicalType": "int8", "nullable": false, "ordinal": 1}],
     "primaryKey": ["note_id"]}
  ]
}`

// legacyAnalyzerCandidateSet is the analyzer's output over the same system:
// one candidate names a table TEI already models, two name the same unadopted
// table, and one names a table the catalog does not have.
func legacyAnalyzerCandidateSet() reacandidate.CandidateSet {
	set := reacandidate.CandidateSet{
		SchemaVersion: "tei.rea.candidate-set/v0",
		Effect:        reacandidate.EffectReadOnly,
		Attempt: reacandidate.AttemptProvenance{
			EvidenceID: "evidence-legacy-1",
			Operation:  "analyze",
			Provider: reacandidate.ProviderDescriptor{
				ID:      "legacy-analyzer",
				Version: "1.0.0",
			},
		},
		Candidates: []reacandidate.StructureCandidate{
			{
				CandidateID: "candidate-customers",
				Kind:        reacandidate.CandidateKindDataElement,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-customers",
					ExternalIdentity:     "public.customers",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
			{
				CandidateID: "candidate-lines-a",
				Kind:        reacandidate.CandidateKindDataElement,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-lines-a",
					ExternalIdentity:     "public.order_lines",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
			{
				CandidateID: "candidate-lines-b",
				Kind:        reacandidate.CandidateKindCrossReference,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-lines-b",
					ExternalIdentity:     "public.order_lines",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
			{
				CandidateID: "candidate-ghost",
				Kind:        reacandidate.CandidateKindDataElement,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-ghost",
					ExternalIdentity:     "public.ghost_table",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
		},
		Qualification:   "candidate-only",
		AuthorityLimits: reacandidate.CandidateAuthorityLimits(),
	}
	// The fingerprint is the candidate-set format's own checksum over the
	// content. It belongs to the input file, not to the attachment under test.
	set.Fingerprint = reacandidate.SetFingerprint(set)
	return set
}

// writeCandidateSet writes a candidate set JSON and returns its path.
func writeCandidateSet(t *testing.T, set reacandidate.CandidateSet) string {
	t.Helper()
	raw, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "candidate-set.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// evidenceStringsEqual compares two string slices element by element.
func evidenceStringsEqual(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// evidenceHasLimit reports whether the report carries one authority limit.
func evidenceHasLimit(limits []string, want string) bool {
	for _, limit := range limits {
		if limit == want {
			return true
		}
	}
	return false
}

// TestAdoptionPlanExternalEvidenceAttachesAnalyzerCandidatesPerTable is the
// independent expectation for the external-evidence aspect: for each observed
// table, how much analyzer evidence names it.
func TestAdoptionPlanExternalEvidenceAttachesAnalyzerCandidatesPerTable(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedLegacySystemTables)
	set := legacyAnalyzerCandidateSet()
	candidates := writeCandidateSet(t, set)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "external-evidence", candidates, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		SchemaVersion string                          `json:"schemaVersion"`
		OK            bool                            `json:"ok"`
		Mode          string                          `json:"mode"`
		Result        adoption.ExternalEvidenceReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.SchemaVersion != "tei.cli.adoption-plan/v0" {
		t.Fatalf("envelope schemaVersion=%q", envelope.SchemaVersion)
	}
	if !envelope.OK {
		t.Fatalf("ok=false: %s", out.String())
	}
	if envelope.Mode != "external-evidence" {
		t.Fatalf("mode=%q, want external-evidence", envelope.Mode)
	}
	result := envelope.Result
	if result.SchemaVersion != adoption.ExternalEvidenceSchemaVersion {
		t.Fatalf("result schemaVersion=%q, want %q", result.SchemaVersion, adoption.ExternalEvidenceSchemaVersion)
	}
	if result.Effect != "read-only" {
		t.Fatalf("effect=%q", result.Effect)
	}
	if result.Database != "sales_core" {
		t.Fatalf("database=%q", result.Database)
	}
	if result.EvidenceID != "evidence-legacy-1" {
		t.Fatalf("evidenceId=%q", result.EvidenceID)
	}
	if result.CandidateSetFingerprint != set.Fingerprint {
		t.Fatalf("candidateSetFingerprint=%q, want %q", result.CandidateSetFingerprint, set.Fingerprint)
	}

	// The expected rows, written by hand from the candidate set above.
	type wantRow struct {
		table string
		state adoption.ExternalEvidenceState
		ids   []string
		kinds []string
	}
	wantRows := []wantRow{
		{"public.customers", adoption.ExternalEvidencePresent,
			[]string{"candidate-customers"}, []string{"data-element"}},
		{"public.order_lines", adoption.ExternalEvidenceAmbiguous,
			[]string{"candidate-lines-a", "candidate-lines-b"},
			[]string{"cross-reference", "data-element"}},
		{"public.shipping_notes", adoption.ExternalEvidenceNone, nil, nil},
	}
	if len(result.Tables) != len(wantRows) {
		t.Fatalf("tables=%d, want %d: %+v", len(result.Tables), len(wantRows), result.Tables)
	}
	for i, want := range wantRows {
		row := result.Tables[i]
		if row.Table != want.table {
			t.Fatalf("table[%d]=%q, want %q", i, row.Table, want.table)
		}
		if row.State != want.state {
			t.Fatalf("%s state=%q, want %q (reasons=%v)", row.Table, row.State, want.state, row.Reasons)
		}
		if !evidenceStringsEqual(row.Candidates, want.ids) {
			t.Fatalf("%s candidates=%v, want %v", row.Table, row.Candidates, want.ids)
		}
		if !evidenceStringsEqual(row.CandidateKinds, want.kinds) {
			t.Fatalf("%s candidateKinds=%v, want %v", row.Table, row.CandidateKinds, want.kinds)
		}
		if len(row.Reasons) == 0 {
			t.Fatalf("%s carries no reason for its state", row.Table)
		}
	}

	// The candidate that names a table the catalog does not have is reported,
	// not dropped.
	if len(result.Unmatched) != 1 || result.Unmatched[0] != "candidate-ghost" {
		t.Fatalf("unmatched=%v, want [candidate-ghost]", result.Unmatched)
	}
	wantTotals := adoption.ExternalEvidenceTotals{Tables: 3, None: 1, Present: 1, Ambiguous: 1}
	if result.Totals != wantTotals {
		t.Fatalf("totals=%+v, want %+v", result.Totals, wantTotals)
	}
	// The attachment states that it promotes nothing: the evidence is a
	// reference, and no gate or coverage state moves because of it.
	if !evidenceHasLimit(result.AuthorityLimits,
		"an-external-candidate-does-not-change-a-coverage-state-or-satisfy-a-gate") {
		t.Fatalf("authorityLimits=%v", result.AuthorityLimits)
	}
}

// TestAdoptionPlanExternalEvidenceRequiresTheCandidateSet keeps the aspect
// honest: without the analyzer's file there is nothing to attach, and a report
// that silently said "no evidence anywhere" would be a false answer.
func TestAdoptionPlanExternalEvidenceRequiresTheCandidateSet(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedLegacySystemTables)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "external-evidence", "", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
	if !strings.Contains(envelope.Error.Message, "-candidate-set") {
		t.Fatalf("message does not name the missing flag: %q", envelope.Error.Message)
	}
}

// TestAdoptionPlanRefusesACandidateSetOutsideTheEvidenceAspect keeps the flag
// honest in the other direction: a file only one aspect reads must not be
// accepted by the others, so a caller never believes a file was read.
func TestAdoptionPlanRefusesACandidateSetOutsideTheEvidenceAspect(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedLegacySystemTables)
	candidates := writeCandidateSet(t, legacyAnalyzerCandidateSet())

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "tables", candidates, 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
}

// TestAdoptionPlanExternalEvidenceRefusesACandidateSetWhoseFingerprintDoesNotMatch
// refuses bytes whose content does not match their own fingerprint: the
// candidate-set contract is the one this repository already checks elsewhere,
// and a second, laxer reader here would be a second contract for the same
// file.
func TestAdoptionPlanExternalEvidenceRefusesACandidateSetWhoseFingerprintDoesNotMatch(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedLegacySystemTables)
	set := legacyAnalyzerCandidateSet()
	set.Fingerprint = "sha256:" + strings.Repeat("0", 64)
	candidates := writeCandidateSet(t, set)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "external-evidence", candidates, 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
	if !strings.Contains(envelope.Error.Message, "fingerprint") {
		t.Fatalf("message does not name the mismatch: %q", envelope.Error.Message)
	}
}

// TestAdoptionPlanExternalEvidenceRefusesAnUnsupportedCandidateSetSchema
// refuses a candidate set whose schema version is not the one this repository
// reads, instead of reading the fields it happens to recognise.
func TestAdoptionPlanExternalEvidenceRefusesAnUnsupportedCandidateSetSchema(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedLegacySystemTables)
	set := legacyAnalyzerCandidateSet()
	set.SchemaVersion = "tei.rea.candidate-set/v9"
	candidates := writeCandidateSet(t, set)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "external-evidence", candidates, 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("envelope=%+v, want INVALID_ARGUMENT", envelope)
	}
	if !strings.Contains(envelope.Error.Message, "tei.rea.candidate-set/v0") {
		t.Fatalf("message does not name the accepted schema version: %q", envelope.Error.Message)
	}
}
