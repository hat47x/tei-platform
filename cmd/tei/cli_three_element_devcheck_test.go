package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The dev-check subcommand runs the whole development-support cycle in one command.
// These expectations are written from what a team running a gate needs — a clear
// verdict, and an honest statement of what the gate did not establish.

type devCheckEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		SchemaVersion      string                            `json:"schemaVersion"`
		ModelID            string                            `json:"modelId"`
		ModelFingerprint   string                            `json:"modelFingerprint"`
		RowsPerData        int                               `json:"rowsPerData"`
		Steps              []threeelement.DevCheckStepResult `json:"steps"`
		ErrorFindings      int                               `json:"errorFindings"`
		BlockedObligations int                               `json:"blockedObligations"`
		RowViolations      int                               `json:"rowViolations"`
		Clean              bool                              `json:"clean"`
		NotCovered         []string                          `json:"notCovered"`
		AuthorityLimits    []string                          `json:"authorityLimits"`
		Described          []string                          `json:"described"`
		MergeBlocking      bool                              `json:"mergeBlocking"`
		GateRefused        bool                              `json:"gateRefused"`
	} `json:"result"`
}

func runDevCheck(t *testing.T, args ...string) (devCheckEnvelope, int) {
	t.Helper()
	var out bytes.Buffer
	code, err := runThreeElementCommand(append([]string{"dev-check"}, args...), &out)
	if err != nil {
		t.Fatalf("dev-check %v: %v", args, err)
	}
	var envelope devCheckEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("dev-check %v produced invalid JSON: %v\n%s", args, err, out.String())
	}
	return envelope, code
}

// The shipped order-system model passes the gate, every step runs, and the row
// step is labelled as proving nothing.
func TestDevCheckPassesTheShippedModel(t *testing.T) {
	envelope, code := runDevCheck(t, "-model", "../../testdata/three-element/order-system/model.json")
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	if envelope.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope = %q", envelope.OKScope)
	}
	if envelope.SchemaVersion != "tei.cli.three-element.dev-check/v0" {
		t.Fatalf("envelope schemaVersion = %q", envelope.SchemaVersion)
	}
	r := envelope.Result
	if r.SchemaVersion != "tei.three-element.dev-check/v0" {
		t.Fatalf("result schemaVersion = %q", r.SchemaVersion)
	}
	if !r.Clean {
		t.Fatalf("the shipped model does not pass the gate: %+v", r.Steps)
	}
	if r.ErrorFindings != 0 || r.RowViolations != 0 {
		t.Fatalf("errorFindings %d, rowViolations %d", r.ErrorFindings, r.RowViolations)
	}
	// Every step recorded, in cycle order.
	if len(r.Steps) != len(threeelement.DevCheckSteps()) {
		t.Fatalf("%d step(s), want %d", len(r.Steps), len(threeelement.DevCheckSteps()))
	}
	for i, step := range threeelement.DevCheckSteps() {
		if r.Steps[i].Step != step {
			t.Fatalf("step %d is %q, want %q", i, r.Steps[i].Step, step)
		}
	}
	// The row step ran on generated candidates, so the answer says it proved
	// nothing rather than showing it as a pass.
	for _, step := range r.Steps {
		if step.Step != "check-rows" {
			continue
		}
		if !step.ProvesNothing {
			t.Fatalf("the row step is not labelled as proving nothing")
		}
	}
	// And the answer states the five limits.
	if len(r.NotCovered) != 5 {
		t.Fatalf("notCovered = %v, want 5", r.NotCovered)
	}
	if len(r.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limit")
	}
	// The described lines say "proves nothing" for the vacuous step, so a reader
	// printing the answer learns it without parsing the fields.
	joined := strings.Join(r.Described, "\n")
	if !strings.Contains(joined, "proves nothing") {
		t.Fatalf("described does not say the row step proves nothing: %q", joined)
	}
	if len(r.Described) != len(r.Steps) {
		t.Fatalf("described %d, steps %d", len(r.Described), len(r.Steps))
	}
}

// A model with an error fails the gate, and the failure is visible in the step and
// in the verdict.
func TestDevCheckFailsOnABrokenModel(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/broken.json"
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "broken",
  "name": "Broken",
  "dataElements": [
    {"id": "order", "name": "Order"}
  ],
  "functionElements": [
    {"id": "place", "name": "Place", "operations": [{"dataId": "ghost", "operations": "C"}]}
  ]
}`
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	envelope, code := runDevCheck(t, "-model", path)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	r := envelope.Result
	if r.Clean {
		t.Fatalf("a model with an error passes the gate")
	}
	if r.ErrorFindings == 0 {
		t.Fatalf("the error is not counted")
	}
	// The validate step carries the failure, and the described line says so.
	var validateStep *threeelement.DevCheckStepResult
	for i := range r.Steps {
		if r.Steps[i].Step == "validate" {
			validateStep = &r.Steps[i]
		}
	}
	if validateStep == nil || validateStep.OK {
		t.Fatalf("validate step does not record the failure: %+v", validateStep)
	}
	joined := strings.Join(r.Described, "\n")
	if !strings.Contains(joined, "(failed)") {
		t.Fatalf("described does not mark the failed step: %q", joined)
	}
}

// A non-positive row count is refused before the model is read.
func TestDevCheckRefusesANonPositiveRowCount(t *testing.T) {
	for _, count := range []string{"0", "-1"} {
		envelope, code := runDevCheck(t,
			"-model", "../../testdata/three-element/order-system/model.json", "-rows", count)
		if code != 2 {
			t.Fatalf("-rows %s exited %d, want 2", count, code)
		}
		if envelope.Error == nil {
			t.Fatalf("-rows %s produced no error", count)
		}
	}
}

// A missing model is refused.
func TestDevCheckRefusesAMissingModel(t *testing.T) {
	envelope, code := runDevCheck(t)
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

// The command is advertised with the flag it requires and the version it writes.
func TestDevCheckIsAdvertised(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "dev-check" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no dev-check subcommand")
	}
	if len(record.RequiredFlags) != 1 || record.RequiredFlags[0] != "model" {
		t.Fatalf("required flags = %v", record.RequiredFlags)
	}
	if record.Output != "tei.cli.three-element.dev-check/v0" {
		t.Fatalf("advertised output = %q", record.Output)
	}
}

// Supplying a row set makes the row step evidence, so the gate can fail on data a
// developer wrote. Without this the gate's row step was vacuous by construction.
func TestDevCheckChecksASuppliedRowSet(t *testing.T) {
	dir := t.TempDir()
	rowsPath := dir + "/rows.json"
	document := `{
  "schemaVersion": "hand-written",
  "modelId": "customer",
  "rows": [
    {"dataId": "customer", "index": 0, "values": [{"attribute": "customerId", "type": "text", "value": "c-1"}]},
    {"dataId": "customer", "index": 1, "values": [{"attribute": "customerId", "type": "text", "value": "c-1"}]}
  ]
}`
	if err := os.WriteFile(rowsPath, []byte(document), 0o600); err != nil {
		t.Fatalf("write rows: %v", err)
	}
	modelPath := dir + "/model.json"
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "customer",
  "name": "Customer model",
  "dataElements": [
    {"id": "customer", "name": "Customer",
     "attributes": [{"id": "customerId", "name": "Customer ID", "type": "text", "key": true}],
     "compositeKey": ["customerId"]}
  ]
}`
	if err := os.WriteFile(modelPath, []byte(model), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	envelope, code := runDevCheck(t, "-model", modelPath, "-rows-file", rowsPath)
	if code != 0 || !envelope.OK {
		t.Fatalf("exited %d: %+v", code, envelope)
	}
	r := envelope.Result
	// The supplied set has a duplicate key, so the gate must fail on it.
	if r.Clean {
		t.Fatalf("a supplied set with a duplicate key passes the gate")
	}
	if r.RowViolations == 0 {
		t.Fatalf("the duplicate key is not counted")
	}
	// The row step judged real data, so it is not marked vacuous.
	for _, step := range r.Steps {
		if step.Step != "check-rows" {
			continue
		}
		if step.ProvesNothing {
			t.Fatalf("the row step on a supplied set is marked as proving nothing")
		}
	}
	// The test-data step says it read a supplied set.
	for _, step := range r.Steps {
		if step.Step != "test-data" {
			continue
		}
		if !strings.Contains(step.Detail, "supplied") {
			t.Fatalf("the test-data step does not say the set was supplied: %q", step.Detail)
		}
	}
}

// Passing both -rows and -rows-file is ambiguous and refused.
func TestDevCheckRefusesBothRowSources(t *testing.T) {
	dir := t.TempDir()
	rowsPath := dir + "/rows.json"
	if err := os.WriteFile(rowsPath, []byte(`{"schemaVersion":"hand-written","rows":[]}`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	envelope, code := runDevCheck(t,
		"-model", "../../testdata/three-element/order-system/model.json",
		"-rows", "2", "-rows-file", rowsPath)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", envelope.Error)
	}
}

// An unreadable row set keeps its own refusal code.
func TestDevCheckReportsAnUnreadableRowSet(t *testing.T) {
	envelope, code := runDevCheck(t,
		"-model", "../../testdata/three-element/order-system/model.json",
		"-rows-file", "../../testdata/three-element/no-such-rows.json")
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "ROWS_LOAD_FAILED" {
		t.Fatalf("error = %+v, want ROWS_LOAD_FAILED", envelope.Error)
	}
}

// The advertised surface names the row set path.
func TestDevCheckAdvertisesTheRowSetFlag(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "dev-check" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no dev-check subcommand")
	}
	seen := false
	for _, name := range record.OptionalFlags {
		if name == "rows-file" {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("the advertisement does not list -rows-file: %v", record.OptionalFlags)
	}
}

// A gate must be something CI can fail on. Every sibling projection exits 0 with
// ok:true even when it finds problems, because `ok` describes whether the report was
// produced. That convention is right for a projection and wrong for a gate, so -gate
// makes a merge-blocking model exit 3 and leaves the default invocation untouched.
func TestDevCheckGateExitsNonZeroOnAMergeBlockingModel(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/xref.json"
	// A dangling cross reference: a warning, not an error, but the model states a
	// declaration its own contents cannot settle.
	document := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "xref",
  "name": "Xref",
  "dataElements": [{"id": "order", "name": "Order"}],
  "functionElements": [{"id": "submit", "name": "Submit"}],
  "crossReferences": [
    {"id": "x-bad", "kind": "function-to-data", "fromKind": "function", "fromId": "submit",
     "toKind": "data", "toId": "absent", "directed": true}
  ]
}`
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}

	// With -gate the command refuses the model.
	envelope, code := runDevCheck(t, "-model", path, "-gate")
	if code != 3 {
		t.Fatalf("exited %d, want 3 for a merge-blocking model under -gate", code)
	}
	// The payload says the same thing as the exit code, so a caller reading either
	// learns the same fact.
	if !envelope.Result.GateRefused {
		t.Fatalf("the payload does not say the gate refused the model")
	}
	if !envelope.Result.MergeBlocking {
		t.Fatalf("the payload does not say the model is merge-blocking")
	}

	// Without -gate the projection contract is unchanged: exit 0, ok:true.
	envelope, code = runDevCheck(t, "-model", path)
	if code != 0 {
		t.Fatalf("exited %d without -gate, want 0: only -gate turns the verdict into an exit code", code)
	}
	if !envelope.OK {
		t.Fatalf("the projection did not report ok:true")
	}
	if envelope.Result.GateRefused {
		t.Fatalf("the payload claims the gate refused the model although -gate was not given")
	}
}

// A sound model passes the gate: the exit code is about the model, not about whether
// -gate was given.
func TestDevCheckGatePassesASoundModel(t *testing.T) {
	model := "../../testdata/three-element/order-system/model.json"
	envelope, code := runDevCheck(t, "-model", model, "-gate")
	if code != 0 {
		t.Fatalf("exited %d, want 0 for a sound model under -gate", code)
	}
	if !envelope.OK || envelope.Result.GateRefused {
		t.Fatalf("a sound model was refused: ok=%v gateRefused=%v",
			envelope.OK, envelope.Result.GateRefused)
	}
	if envelope.Result.MergeBlocking {
		t.Fatalf("the shipped model is reported as merge-blocking")
	}
}

// The advertisement names -gate, because a caller has to be able to find it.
func TestDevCheckAdvertisesTheGateFlag(t *testing.T) {
	var record *cliSubcommandRecord
	for i := range threeElementSubcommands {
		if threeElementSubcommands[i].Name == "dev-check" {
			record = &threeElementSubcommands[i]
		}
	}
	if record == nil {
		t.Fatalf("the discovery table has no dev-check subcommand")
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

// dev-check must refuse a model that declares no table BEFORE opening a connection, by
// the same rule check-rows follows: there is nothing to read, and deriving a table name
// from an identity would invent a declaration the model never made.
//
// The proof that no connection was attempted is that the DSN cannot be reached. If the
// refusal happened after connecting, the error would be the dial failure.
func TestDevCheckRefusesAnUnmappedModelWithoutConnecting(t *testing.T) {
	unreachable := "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=1"
	// order-system declares no table on any Data element.
	envelope, code := runDevCheck(t,
		"-model", "../../testdata/three-element/order-system/model.json",
		"-rows-dsn", unreachable)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.OK {
		t.Fatalf("an unmapped model was accepted")
	}
	if envelope.Error == nil || envelope.Error.Code != "PERSISTENCE_UNMAPPED" {
		t.Fatalf("error = %+v, want PERSISTENCE_UNMAPPED", envelope.Error)
	}
	if strings.Contains(envelope.Error.Message, "connect") {
		t.Fatalf("the refusal mentions a connection, so the read was attempted: %q",
			envelope.Error.Message)
	}
}

// A model that declares a table is not refused up front: the read is attempted and fails
// as a read failure, not as an unmapped model.
func TestDevCheckAttemptsTheReadForAMappedModel(t *testing.T) {
	dir := t.TempDir()
	modelPath := dir + "/model.json"
	mapped := `{
  "schemaVersion": "tei.three-element.model/v0",
  "effect": "read-only",
  "modelId": "probe",
  "name": "Probe",
  "dataElements": [
    {"id": "order", "name": "Order", "table": "shop_order", "compositeKey": ["orderId"],
     "attributes": [{"id": "orderId", "name": "Order ID", "type": "text", "key": true}]}
  ]
}`
	if err := os.WriteFile(modelPath, []byte(mapped), 0o600); err != nil {
		t.Fatalf("write model: %v", err)
	}
	unreachable := "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=1"
	envelope, code := runDevCheck(t, "-model", modelPath, "-rows-dsn", unreachable)
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "ROWS_LOAD_FAILED" {
		t.Fatalf("error = %+v, want ROWS_LOAD_FAILED (the read was attempted)", envelope.Error)
	}
}

// The three row sources are mutually exclusive.
func TestDevCheckRefusesTwoRowSources(t *testing.T) {
	model := "../../testdata/three-element/order-system/model.json"
	envelope, code := runDevCheck(t, "-model", model,
		"-rows-file", "../../testdata/three-element/obligation-fixture/model.json",
		"-rows-dsn", "postgres://nobody@127.0.0.1:1/none")
	if code != 2 {
		t.Fatalf("exited %d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v, want INVALID_ARGUMENT", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "not more") {
		t.Fatalf("the message does not say only one source is accepted: %q", envelope.Error.Message)
	}
}
