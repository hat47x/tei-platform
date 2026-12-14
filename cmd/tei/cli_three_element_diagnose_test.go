package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The diagnose subcommand turns a validation report into something a developer
// can act on. These expectations are written from what ok:false leaves unclear —
// which declaration, of which kind — and not from the command's output.

type diagnoseEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion    string                   `json:"schemaVersion"`
		ModelID          string                   `json:"modelId"`
		ModelFingerprint string                   `json:"modelFingerprint"`
		OK               bool                     `json:"ok"`
		ErrorCount       int                      `json:"errorCount"`
		WarningCount     int                      `json:"warningCount"`
		Diagnoses        []threeelement.Diagnosis `json:"diagnoses"`
		ByCode           map[string]int           `json:"byCode"`
		NotCovered       []string                 `json:"notCovered"`
		AuthorityLimits  []string                 `json:"authorityLimits"`
	} `json:"result"`
}

func runDiagnose(t *testing.T, args ...string) (diagnoseEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"diagnose"}, args...), &out)
	if err != nil {
		t.Fatalf("diagnose %v: %v", args, err)
	}
	var envelope diagnoseEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("diagnose %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// A clean model produces no diagnosis, and the limits travel so a consumer does
// not read the empty list as acceptance.
func TestDiagnoseOfACleanModelIsEmpty(t *testing.T) {
	envelope, code := runDiagnose(t, "-model", selfModelPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope = %q", envelope.OKScope)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.diagnose/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if len(envelope.Result.Diagnoses) != 0 {
		t.Fatalf("the shipped self-model produced %d diagnosis(es)", len(envelope.Result.Diagnoses))
	}
	if len(envelope.Result.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", envelope.Result.NotCovered)
	}
	found := false
	for _, limit := range envelope.Result.NotCovered {
		if limit == threeelement.DiagnosisNotCoveredFix {
			found = true
		}
	}
	if !found {
		t.Fatalf("the answer does not say the fix itself is out of scope")
	}
}

// A model with a dangling operation target and a bad attribute type produces two
// findings, each naming its declaration kind and the field to look at.
func TestDiagnoseNamesTheDeclarationAndTheNextField(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/bad.json"
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "bad",
  "name": "Bad",
  "dataElements": [
    {"id": "order", "name": "Order", "attributes": [
      {"id": "amount", "name": "Amount", "type": "not-a-type"}
    ]}
  ],
  "functionElements": [
    {"id": "place", "name": "Place", "operations": [
      {"dataId": "ghost", "operations": "C"}
    ]}
  ]
}`
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	envelope, code := runDiagnose(t, "-model", path)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	r := envelope.Result
	if r.OK {
		t.Fatalf("the invalid model is reported as structurally sound")
	}
	if r.ErrorCount == 0 || r.WarningCount == 0 {
		t.Fatalf("counts error=%d warning=%d, want both", r.ErrorCount, r.WarningCount)
	}
	if len(r.Diagnoses) != r.ErrorCount+r.WarningCount {
		t.Fatalf("list %d, counts %d", len(r.Diagnoses), r.ErrorCount+r.WarningCount)
	}

	// The error comes first: a developer reads the blocking finding before the
	// warning.
	if r.Diagnoses[0].Severity != threeelement.SeverityError {
		t.Fatalf("first diagnosis is %q", r.Diagnoses[0].Severity)
	}
	for _, diagnosis := range r.Diagnoses {
		if diagnosis.NextAction == "" {
			t.Errorf("%s has no next action", diagnosis.Code)
		}
		if len(diagnosis.Subjects) == 0 {
			t.Errorf("%s names no subject", diagnosis.Code)
		}
	}

	// The dangling target is undeclared; the Data element is declared as data.
	for _, diagnosis := range r.Diagnoses {
		switch diagnosis.Code {
		case "UNKNOWN_OPERATION_TARGET":
			sawGhost, sawPlace := false, false
			for _, subject := range diagnosis.Subjects {
				if subject.ID == "ghost" {
					sawGhost = true
					if subject.Declared {
						t.Errorf("a dangling target is reported as declared")
					}
				}
				if subject.ID == "place" {
					sawPlace = true
					if subject.Kind != "function" || !subject.Declared {
						t.Errorf("function subject = %+v", subject)
					}
				}
			}
			if !sawGhost || !sawPlace {
				t.Errorf("subjects = %+v, want both place and ghost", diagnosis.Subjects)
			}
		case "UNKNOWN_ATTRIBUTE_TYPE":
			if len(diagnosis.Subjects) == 0 || diagnosis.Subjects[0].Kind != "data" {
				t.Errorf("attribute-type subjects = %+v, want data", diagnosis.Subjects)
			}
			if !strings.Contains(diagnosis.NextAction, "attributes") {
				t.Errorf("the next action does not name the attribute field: %q", diagnosis.NextAction)
			}
		}
	}

	// The byCode table is derived from the list.
	sum := 0
	for _, n := range r.ByCode {
		sum += n
	}
	if sum != len(r.Diagnoses) {
		t.Fatalf("byCode sums to %d, list has %d", sum, len(r.Diagnoses))
	}
}

// A missing required flag is refused before any file is read.
func TestDiagnoseRefusesAMissingModel(t *testing.T) {
	envelope, code := runDiagnose(t)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "-model") {
		t.Fatalf("the refusal does not name -model: %q", envelope.Error.Message)
	}
}

// A model that does not load keeps the shared MODEL_LOAD_FAILED code.
func TestDiagnoseReportsAModelThatDoesNotLoad(t *testing.T) {
	envelope, code := runDiagnose(t, "-model", "../../testdata/three-element/no-such.json")
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "MODEL_LOAD_FAILED" {
		t.Fatalf("error = %+v", envelope.Error)
	}
}

// The command is advertised with the flag it requires and the version it writes.
func TestDiagnoseIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "diagnose" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no diagnose subcommand")
	}
	if len(record.RequiredFlags) != 1 || record.RequiredFlags[0] != "model" {
		t.Fatalf("advertised required flags = %v", record.RequiredFlags)
	}
	if record.Output != "tei.cli.three-element.diagnose/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}
