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

// The impact subcommand projects the package's AnalyzeImpact, which had no caller
// before it (#6113, method contract §35.3). These expectations are written from the
// meaning of the projection — the model document's own declared references — and
// are not read back from the command's output.

// impactEnvelope is the decoded response.
type impactEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion   string                           `json:"schemaVersion"`
		SubjectID       string                           `json:"subjectId"`
		SubjectKind     string                           `json:"subjectKind"`
		Impacts         []threeelement.ModelChangeImpact `json:"impacts"`
		EmptyMeans      string                           `json:"emptyMeans"`
		NotCovered      []string                         `json:"notCovered"`
		AuthorityLimits []string                         `json:"authorityLimits"`
		StructuralOK    bool                             `json:"structuralOk"`
	} `json:"result"`
}

// runImpact runs the subcommand and decodes the envelope.
func runImpact(t *testing.T, args ...string) (impactEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"impact"}, args...), &out)
	if err != nil {
		t.Fatalf("impact %v: %v", args, err)
	}
	var envelope impactEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("impact %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// The self-model declares cross references from validate to validationReport and
// from crud to crudTableRow, and validationReport has a relation to
// diagnosticDeclaration. Edge direction comes from the declaration that carries it.
func TestImpactReportsTheSelfModelsDeclaredReferences(t *testing.T) {
	envelope, code := runImpact(t, "-model", selfModelPath,
		"-subject-id", "validationReport", "-subject-kind", threeelement.ImpactSubjectKindData)
	if code != 0 || !envelope.OK {
		t.Fatalf("impact exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope = %q, want %q", envelope.OKScope, threeelement.OKScopeProjectionProducedOnly)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.impact/v0" {
		t.Fatalf("envelope schemaVersion = %q, want the advertised tei.cli.three-element.impact/v0", envelope.SchemaVersion)
	}
	// The envelope and the inner projection carry different versions, the same
	// way diff does: the envelope names the CLI surface, the document names the
	// projection.
	if envelope.Result.SchemaVersion != "tei.three-element.impact/v0" {
		t.Fatalf("projection schemaVersion = %q, want tei.three-element.impact/v0", envelope.Result.SchemaVersion)
	}

	// Written by hand from model.json: validate declares a function-to-data
	// reference to validationReport (so validate is referenced-by from the data's
	// point of view), and validationReport declares a relation to
	// diagnosticDeclaration (so diagnosticDeclaration is referenced).
	got := map[string]bool{}
	for _, impact := range envelope.Result.Impacts {
		got[impact.Impact+"|"+impact.Direction+"|"+impact.SubjectKind+"|"+impact.SubjectID] = true
	}
	for _, want := range []string{
		"cross-reference|referenced-by|function|validate",
		"relation|references|data|diagnosticDeclaration",
	} {
		if !got[want] {
			t.Errorf("the fixture declares %s but the command did not report it: %+v", want, envelope.Result.Impacts)
		}
	}
	if len(envelope.Result.Impacts) == 0 {
		t.Fatalf("the command reported no impacts for a referenced element")
	}
	// The subject is echoed, so a caller can tell which element the answer is about.
	if envelope.Result.SubjectID != "validationReport" || envelope.Result.SubjectKind != "data" {
		t.Fatalf("the answer does not echo the question: %+v", envelope.Result)
	}
}

// A structural verdict travels beside the projection, the same way crud and
// crud-cell carry it, and it must not change the envelope's ok: the projection was
// produced either way.
func TestImpactCarriesTheStructuralVerdictWithoutClaimingSoundness(t *testing.T) {
	envelope, code := runImpact(t, "-model", selfModelPath,
		"-subject-id", "validationReport", "-subject-kind", threeelement.ImpactSubjectKindData)
	if code != 0 || !envelope.OK {
		t.Fatalf("impact exited %d: %+v", code, envelope)
	}
	// The self-model validates without findings, so the verdict is true here; the
	// point is that the field is present and is the same verdict validate reports.
	validate := runThreeElementEnvelope(t, "validate", "-model", selfModelPath)
	if envelope.Result.StructuralOK != (validate["ok"] == true) {
		t.Fatalf("structuralOk = %v but validate said ok=%v", envelope.Result.StructuralOK, validate["ok"])
	}
}

// A malformed invocation is refused before any file is read, with exit 2.
func TestImpactRefusesMissingRequiredFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"no kind", []string{"-model", selfModelPath, "-subject-id", "validationReport"}},
		{"no id", []string{"-model", selfModelPath, "-subject-kind", "data"}},
		{"no model", []string{"-subject-id", "validationReport", "-subject-kind", "data"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, code := runImpact(t, tc.args...)
			if code != 2 {
				t.Fatalf("exited %d, want 2", code)
			}
			if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
			}
		})
	}
}

// A kind the projection cannot resolve and an ID the model does not declare are
// refused with different codes: "cannot judge" and "no such element" are not the
// same answer, and neither is an empty list.
func TestImpactRefusesAKindAndAnIDItCannotResolve(t *testing.T) {
	t.Run("kind", func(t *testing.T) {
		envelope, code := runImpact(t, "-model", selfModelPath,
			"-subject-id", "validationReport", "-subject-kind", "process")
		if code != 2 {
			t.Fatalf("exited %d, want 2", code)
		}
		if envelope.Error == nil || envelope.Error.Code != "IMPACT_SUBJECT_KIND_UNSUPPORTED" {
			t.Fatalf("error = %+v", envelope.Error)
		}
	})
	t.Run("id", func(t *testing.T) {
		envelope, code := runImpact(t, "-model", selfModelPath,
			"-subject-id", "no-such-element", "-subject-kind", "data")
		if code != 2 {
			t.Fatalf("exited %d, want 2", code)
		}
		if envelope.Error == nil || envelope.Error.Code != "IMPACT_SUBJECT_NOT_FOUND" {
			t.Fatalf("error = %+v", envelope.Error)
		}
	})
}

// A model file that does not load is a different failure from a bad subject, and
// keeps the shared MODEL_LOAD_FAILED code.
func TestImpactReportsAModelThatDoesNotLoad(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{"), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	envelope, code := runImpact(t, "-model", broken,
		"-subject-id", "order", "-subject-kind", "data")
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "MODEL_LOAD_FAILED" {
		t.Fatalf("error = %+v", envelope.Error)
	}
}

// The limits and the empty-list meaning travel in the response, so a consumer that
// never reads the guide still receives them.
func TestImpactAdvertisesItsLimitsWithTheAnswer(t *testing.T) {
	// order-system declares data "customer" and no reference to it in the fixture's
	// own terms is required: use a subject with no declared reference instead.
	dir := t.TempDir()
	model := filepath.Join(dir, "lonely.json")
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "lonely",
  "name": "Lonely",
  "dataElements": [{"id": "memo", "name": "Memo"}]
}`
	if err := os.WriteFile(model, []byte(document), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	envelope, code := runImpact(t, "-model", model, "-subject-id", "memo", "-subject-kind", "data")
	if code != 0 || !envelope.OK {
		t.Fatalf("impact exited %d: %+v", code, envelope)
	}
	if len(envelope.Result.Impacts) != 0 {
		t.Fatalf("an unreferenced element reported impacts: %+v", envelope.Result.Impacts)
	}
	if !strings.Contains(envelope.Result.EmptyMeans, "does not mean") {
		t.Fatalf("emptyMeans does not say an empty list is not proof: %q", envelope.Result.EmptyMeans)
	}
	if len(envelope.Result.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", envelope.Result.NotCovered)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// The command is advertised: `tei commands` names it with the flags it requires,
// and `-h` prints the same grammar. Both are read from the discovery table, so a
// command added without an advertisement fails here.
func TestImpactIsAdvertisedWithItsRequiredFlags(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "impact" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no impact subcommand")
	}
	for _, want := range []string{"model", "subject-id", "subject-kind"} {
		found := false
		for _, name := range record.RequiredFlags {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the advertisement does not list -%s as required", want)
		}
	}
	if record.Output != "tei.cli.three-element.impact/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}

	// The refusal message names the same three flags, so the advertisement and the
	// error agree.
	envelope, _ := runImpact(t)
	if envelope.Error == nil {
		t.Fatalf("impact with no flags succeeded")
	}
	for _, want := range []string{"-model", "-subject-id", "-subject-kind"} {
		if !strings.Contains(envelope.Error.Message, want) {
			t.Errorf("the refusal message does not name %s: %q", want, envelope.Error.Message)
		}
	}
}
