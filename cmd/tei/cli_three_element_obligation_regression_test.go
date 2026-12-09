package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The obligation-regression subcommand answers what an obligation list cannot:
// which checks a model change added, removed, or changed the status of. These
// expectations are written from the meaning of a regression comparison, not read
// back from the command.

type obligationRegressionEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion   string                               `json:"schemaVersion"`
		BeforeID        string                               `json:"beforeId"`
		AfterID         string                               `json:"afterId"`
		Changes         []threeelement.ObligationChange      `json:"changes"`
		Summary         threeelement.ObligationChangeSummary `json:"summary"`
		Described       []string                             `json:"described"`
		GateRefused     bool                                 `json:"gateRefused"`
		EmptyMeans      string                               `json:"emptyMeans"`
		NotCovered      []string                             `json:"notCovered"`
		AuthorityLimits []string                             `json:"authorityLimits"`
	} `json:"result"`
}

func runObligationRegression(t *testing.T, args ...string) (obligationRegressionEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"obligation-regression"}, args...), &out)
	if err != nil {
		t.Fatalf("obligation-regression %v: %v", args, err)
	}
	var envelope obligationRegressionEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("obligation-regression %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// Comparing the shipped self-model with itself yields no change, and the answer
// says what an empty list does not establish.
func TestObligationRegressionOfAModelWithItselfIsEmpty(t *testing.T) {
	envelope, code := runObligationRegression(t, "-before", selfModelPath, "-after", selfModelPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeComparisonProducedOnly {
		t.Fatalf("okScope = %q, want %q", envelope.OKScope, threeelement.OKScopeComparisonProducedOnly)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.obligation-regression/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	if len(envelope.Result.Changes) != 0 {
		t.Fatalf("a model compared with itself reported %d change(s)", len(envelope.Result.Changes))
	}
	if !strings.Contains(envelope.Result.EmptyMeans, "does not prove") {
		t.Fatalf("emptyMeans does not say an empty list is not proof: %q", envelope.Result.EmptyMeans)
	}
	// The models are named, so a reviewer knows which pair was compared.
	if envelope.Result.BeforeID == "" || envelope.Result.AfterID == "" {
		t.Fatalf("the answer does not name both models: %+v", envelope.Result)
	}
}

// The order-system model and the fixed fixture state different obligations, so a
// comparison between them reports changes and describes each one in a line.
func TestObligationRegressionBetweenTwoShippedModels(t *testing.T) {
	before := "../../testdata/three-element/order-system/model.json"
	after := "../../testdata/three-element/obligation-fixture/model.json"
	envelope, code := runObligationRegression(t, "-before", before, "-after", after)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.Result.Summary.Total != len(envelope.Result.Changes) {
		t.Fatalf("summary total %d, list %d",
			envelope.Result.Summary.Total, len(envelope.Result.Changes))
	}
	if len(envelope.Result.Changes) == 0 {
		t.Fatalf("two models with different declarations reported no change")
	}
	// Every change is described, one line each, so a caller printing the answer
	// does not have to build a sentence from the fields.
	if len(envelope.Result.Described) != len(envelope.Result.Changes) {
		t.Fatalf("described %d change(s), list has %d",
			len(envelope.Result.Described), len(envelope.Result.Changes))
	}
	for i, line := range envelope.Result.Described {
		if strings.TrimSpace(line) == "" {
			t.Fatalf("described[%d] is empty", i)
		}
		// The line starts with the sign that says which direction the change went.
		switch envelope.Result.Changes[i].Kind {
		case threeelement.ObligationChangeAdded:
			if !strings.HasPrefix(line, "+") {
				t.Errorf("described[%d] = %q, want it to start with +", i, line)
			}
		case threeelement.ObligationChangeRemoved:
			if !strings.HasPrefix(line, "-") {
				t.Errorf("described[%d] = %q, want it to start with -", i, line)
			}
		case threeelement.ObligationChangeStatus:
			if !strings.HasPrefix(line, "~") {
				t.Errorf("described[%d] = %q, want it to start with ~", i, line)
			}
		}
	}
	// The limits travel with the answer.
	if len(envelope.Result.NotCovered) != 4 {
		t.Fatalf("notCovered = %v, want the 4 limits", envelope.Result.NotCovered)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
}

// A missing required flag is refused before any file is read.
func TestObligationRegressionRefusesMissingFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"only before", []string{"-before", selfModelPath}},
		{"only after", []string{"-after", selfModelPath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			envelope, code := runObligationRegression(t, tc.args...)
			if code != 2 {
				t.Fatalf("exited %d, want 2", code)
			}
			if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
			}
			for _, flag := range []string{"-before", "-after"} {
				if !strings.Contains(envelope.Error.Message, flag) {
					t.Errorf("the refusal does not name %s: %q", flag, envelope.Error.Message)
				}
			}
		})
	}
}

// A model that does not load keeps the shared MODEL_LOAD_FAILED code.
func TestObligationRegressionReportsAModelThatDoesNotLoad(t *testing.T) {
	envelope, code := runObligationRegression(t,
		"-before", "../../testdata/three-element/no-such-model.json", "-after", selfModelPath)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "MODEL_LOAD_FAILED" {
		t.Fatalf("error = %+v, want MODEL_LOAD_FAILED", envelope.Error)
	}
}

// The command is advertised with the flags it requires and the version it writes.
func TestObligationRegressionIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "obligation-regression" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no obligation-regression subcommand")
	}
	if len(record.RequiredFlags) != 2 || record.RequiredFlags[0] != "before" || record.RequiredFlags[1] != "after" {
		t.Fatalf("advertised required flags = %v, want [before after]", record.RequiredFlags)
	}
	if record.Output != "tei.cli.three-element.obligation-regression/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}

// A gate a CI step can fail on. A removed obligation is a check nobody will run
// again, so -gate refuses the change; an added obligation is new work, not lost
// coverage, and is not refused. The default invocation keeps the projection contract.
func TestObligationRegressionGateRefusesALostObligation(t *testing.T) {
	dir := t.TempDir()
	beforePath := dir + "/before.json"
	// A model with a declared key: two key obligations.
	before := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "probe",
  "name": "Probe",
  "dataElements": [
    {"id": "order", "name": "Order", "compositeKey": ["orderId"],
     "attributes": [{"id": "orderId", "name": "Order ID", "type": "text", "key": true}]}
  ]
}`
	if err := os.WriteFile(beforePath, []byte(before), 0o600); err != nil {
		t.Fatalf("write before: %v", err)
	}
	afterPath := dir + "/after.json"
	// The same element with the key dropped: both key obligations disappear.
	after := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "probe",
  "name": "Probe",
  "dataElements": [
    {"id": "order", "name": "Order",
     "attributes": [{"id": "orderId", "name": "Order ID", "type": "text"}]}
  ]
}`
	if err := os.WriteFile(afterPath, []byte(after), 0o600); err != nil {
		t.Fatalf("write after: %v", err)
	}

	// With -gate the change is refused, because the checks it removed would not run.
	envelope, code := runObligationRegression(t, "-before", beforePath, "-after", afterPath, "-gate")
	if code != 3 {
		t.Fatalf("exited %d, want 3 when a change removes an obligation", code)
	}
	if !envelope.Result.GateRefused {
		t.Fatalf("the payload does not say the gate refused the change")
	}
	if envelope.Result.Summary.ByKind["removed"] == 0 {
		t.Fatalf("the comparison reports no removed obligation")
	}

	// Without -gate the projection contract is unchanged: exit 0, ok:true.
	envelope, code = runObligationRegression(t, "-before", beforePath, "-after", afterPath)
	if code != 0 {
		t.Fatalf("exited %d without -gate, want 0", code)
	}
	if !envelope.OK || envelope.Result.GateRefused {
		t.Fatalf("the projection did not behave as a projection: ok=%v gateRefused=%v",
			envelope.OK, envelope.Result.GateRefused)
	}
}

// An added obligation is new work, not lost coverage, so -gate does not refuse it.
func TestObligationRegressionGateAllowsAnAddedObligation(t *testing.T) {
	dir := t.TempDir()
	beforePath := dir + "/before.json"
	before := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "probe",
  "name": "Probe",
  "dataElements": [{"id": "order", "name": "Order"}]
}`
	if err := os.WriteFile(beforePath, []byte(before), 0o600); err != nil {
		t.Fatalf("write before: %v", err)
	}
	afterPath := dir + "/after.json"
	after := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "probe",
  "name": "Probe",
  "dataElements": [
    {"id": "order", "name": "Order", "compositeKey": ["orderId"],
     "attributes": [{"id": "orderId", "name": "Order ID", "type": "text", "key": true}]}
  ]
}`
	if err := os.WriteFile(afterPath, []byte(after), 0o600); err != nil {
		t.Fatalf("write after: %v", err)
	}

	envelope, code := runObligationRegression(t, "-before", beforePath, "-after", afterPath, "-gate")
	if code != 0 {
		t.Fatalf("exited %d, want 0: an added obligation is not lost coverage", code)
	}
	if envelope.Result.GateRefused {
		t.Fatalf("the gate refused a change that only added obligations")
	}
	if envelope.Result.Summary.ByKind["added"] == 0 {
		t.Fatalf("the comparison reports no added obligation")
	}
}

// The advertisement names -gate, because a caller has to be able to find it.
func TestObligationRegressionAdvertisesTheGateFlag(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "obligation-regression" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no obligation-regression subcommand")
	}
	seen := false
	for _, name := range record.OptionalFlags {
		if name == "gate" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("the advertisement does not list -gate: %v", record.OptionalFlags)
	}
}
