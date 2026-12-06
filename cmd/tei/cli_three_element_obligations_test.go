package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The obligations subcommand projects #4134 P0-A: the verification obligations
// one accepted three-element model states. These expectations are written from the
// issue's meaning — candidates with a source and a status, never a promotion of a
// guess to an accepted requirement — and are not read back from the command.

// obligationsEnvelope decodes the response.
type obligationsEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion    string                         `json:"schemaVersion"`
		ModelID          string                         `json:"modelId"`
		ModelFingerprint string                         `json:"modelFingerprint"`
		Obligations      []threeelement.Obligation      `json:"obligations"`
		Summary          threeelement.ObligationSummary `json:"summary"`
		NotCovered       []string                       `json:"notCovered"`
		AuthorityLimits  []string                       `json:"authorityLimits"`
		StructuralOK     bool                           `json:"structuralOk"`
	} `json:"result"`
}

func runObligations(t *testing.T, args ...string) (obligationsEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"obligations"}, args...), &out)
	if err != nil {
		t.Fatalf("obligations %v: %v", args, err)
	}
	var envelope obligationsEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("obligations %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// The command answers with the projection, qualified: ok means the list was
// produced, not that the model is complete or that anyone accepted it.
func TestObligationsQualifiesItsOK(t *testing.T) {
	envelope, code := runObligations(t, "-model", selfModelPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("obligations exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope = %q, want %q", envelope.OKScope, threeelement.OKScopeProjectionProducedOnly)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.obligations/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if envelope.Result.SchemaVersion != "tei.three-element.obligations/v0" {
		t.Fatalf("projection schemaVersion = %q", envelope.Result.SchemaVersion)
	}
}

// The self-model declares keys, relations, operations, activities and CRUD
// definitions, so its obligations are non-empty and each kind the model can state
// appears. This is written from the fixture's declarations, not from the output.
func TestObligationsFromTheSelfModel(t *testing.T) {
	envelope, code := runObligations(t, "-model", selfModelPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("obligations exited %d: %+v", code, envelope)
	}

	// The fixture declares: composite keys (uniqueness + presence), relations,
	// Function operations, business activities, and CRUD definitions.
	for _, want := range []string{
		threeelement.ObligationKeyUnique,
		threeelement.ObligationKeyPresent,
		threeelement.ObligationRelationResolves,
		threeelement.ObligationOperationResolves,
		threeelement.ObligationActivityResolves,
		threeelement.ObligationCRUDResolves,
	} {
		if envelope.Result.Summary.ByKind[want] == 0 {
			t.Errorf("the fixture declares what %q checks, but no obligation of that kind was produced", want)
		}
	}

	// The self-model validates clean, so nothing is blocked: a blocked obligation
	// would mean the fixture names something it does not declare.
	for _, obligation := range envelope.Result.Obligations {
		if obligation.Status == threeelement.ObligationBlocked {
			t.Errorf("the clean self-model produced a blocked obligation: %+v", obligation)
		}
	}

	// Every obligation names what it reads and what it claims.
	for _, obligation := range envelope.Result.Obligations {
		if obligation.Kind == "" || obligation.Status == "" {
			t.Errorf("obligation has no kind or status: %+v", obligation)
		}
		if obligation.Claim == "" || obligation.Source == "" {
			t.Errorf("obligation does not state its claim or source: %+v", obligation)
		}
		if obligation.SubjectKind == "" || obligation.SubjectID == "" {
			t.Errorf("obligation does not name its subject: %+v", obligation)
		}
	}
}

// The summary is derived from the list, so a consumer can trust either.
func TestObligationsSummaryMatchesTheList(t *testing.T) {
	envelope, _ := runObligations(t, "-model", selfModelPath)
	if envelope.Result.Summary.Total != len(envelope.Result.Obligations) {
		t.Fatalf("summary total %d, list %d",
			envelope.Result.Summary.Total, len(envelope.Result.Obligations))
	}
	kindSum := 0
	for _, n := range envelope.Result.Summary.ByKind {
		kindSum += n
	}
	statusSum := 0
	for _, n := range envelope.Result.Summary.ByStatus {
		statusSum += n
	}
	if kindSum != envelope.Result.Summary.Total || statusSum != envelope.Result.Summary.Total {
		t.Fatalf("summary does not add up: total=%d byKind=%d byStatus=%d",
			envelope.Result.Summary.Total, kindSum, statusSum)
	}
}

// The limits travel with the answer, so a consumer that reads only the list still
// learns what was not derived.
func TestObligationsAdvertiseTheirLimits(t *testing.T) {
	envelope, _ := runObligations(t, "-model", selfModelPath)
	if len(envelope.Result.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", envelope.Result.NotCovered)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
	found := false
	for _, limit := range envelope.Result.AuthorityLimits {
		if strings.Contains(limit, "not-accepted-requirements") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the authority limits do not say the list is not an accepted requirement: %v",
			envelope.Result.AuthorityLimits)
	}
}

// A missing required flag is refused before any file is read.
func TestObligationsRefusesAMissingModel(t *testing.T) {
	envelope, code := runObligations(t)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "-model") {
		t.Fatalf("the refusal does not name -model: %q", envelope.Error.Message)
	}
}

// A model file that does not load keeps the shared MODEL_LOAD_FAILED code.
func TestObligationsReportAModelThatDoesNotLoad(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	envelope, code := runObligations(t, "-model", broken)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "MODEL_LOAD_FAILED" {
		t.Fatalf("error = %+v", envelope.Error)
	}
}

// The command is advertised with the flags it requires and the version it writes.
func TestObligationsIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "obligations" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no obligations subcommand")
	}
	if len(record.RequiredFlags) != 1 || record.RequiredFlags[0] != "model" {
		t.Fatalf("advertised required flags = %v, want [model]", record.RequiredFlags)
	}
	if record.Output != "tei.cli.three-element.obligations/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}

// The structural verdict beside the projection is the same verdict validate
// reports, computed from the same loaded model.
func TestObligationsCarryTheStructuralVerdict(t *testing.T) {
	envelope, _ := runObligations(t, "-model", selfModelPath)
	validate := runThreeElementEnvelope(t, "validate", "-model", selfModelPath)
	if envelope.Result.StructuralOK != (validate["ok"] == true) {
		t.Fatalf("structuralOk = %v but validate said ok=%v",
			envelope.Result.StructuralOK, validate["ok"])
	}
}
