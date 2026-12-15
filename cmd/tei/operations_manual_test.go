package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tei/internal/opsmanual"
)

// operationsManualFixture and operationsManualWorkspace are the inputs the CLI
// reads in this test. They are the same fixture and reference Workspace the
// package test uses, so the CLI is checked against facts and not against its
// own output.
const (
	operationsManualFixture   = "../../testdata/operations-manual/order-entry"
	operationsManualWorkspace = "../../reference/workspace"
)

func TestOperationsManualCommandReadsManualsAndWorkspace(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out, operationsManualFixture, operationsManualWorkspace, "", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, stdout = %s", code, out.String())
	}
	var envelope struct {
		SchemaVersion string           `json:"schemaVersion"`
		OK            bool             `json:"ok"`
		Workspace     *json.RawMessage `json:"workspace"`
		Result        opsManualValue   `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, out.String())
	}
	if envelope.SchemaVersion != "tei.cli.operations-manual/v0" {
		t.Fatalf("schemaVersion = %q", envelope.SchemaVersion)
	}
	if !envelope.OK {
		t.Fatalf("ok = false: %s", out.String())
	}
	if envelope.Workspace == nil {
		t.Fatalf("the Workspace the result was read from is not named")
	}
	if envelope.Result.SchemaVersion != OpsManualSchemaVersion || envelope.Result.Effect != "read-only" {
		t.Fatalf("result identity = %q/%q", envelope.Result.SchemaVersion, envelope.Result.Effect)
	}
	// The record version is part of the contract a caller matches.
	if OpsManualSchemaVersion != "tei.operations.operations-manual/v0" {
		t.Fatalf("OpsManualSchemaVersion = %q", OpsManualSchemaVersion)
	}
	if len(envelope.Result.Reading.Manuals) != 1 {
		t.Fatalf("manuals = %d, want 1", len(envelope.Result.Reading.Manuals))
	}
	if envelope.Result.Reading.Revision == "" {
		t.Fatalf("manual revision is empty")
	}
	// The manual-to-design direction is fixed by the fixture; the
	// design-to-manual direction follows the shared reference Workspace, which
	// other work keeps growing, so it is checked by relation and subject rather
	// than by a total count.
	manualToDesign := 0
	covered := map[string]bool{
		"order_entry.create.sales.order": true,
		"order_entry.read.sales.order":   true,
		"order_entry.list.sales.order":   true,
		"order_entry.update.sales.order": true,
	}
	mustBeGaps := map[string]bool{
		"order_entry.create.sales.order_line": false,
		"order_entry.read.sales.order_line":   false,
		"order_entry.list.sales.order_line":   false,
		"order_entry.update.sales.order_line": false,
	}
	for _, check := range envelope.Result.Consistency.Checks {
		if check.Direction == opsmanual.DirectionManualToDesign {
			manualToDesign++
			continue
		}
		if check.Direction != opsmanual.DirectionDesignToManual {
			t.Fatalf("unexpected design-to-manual check: %+v", check)
		}
		if check.Code == opsmanual.CheckFailureProcedureGap {
			// This fixture states no failure step, so effect operations of the
			// shared reference Workspace are reported as candidate points.
			continue
		}
		if check.Code != opsmanual.CheckManualGap {
			t.Fatalf("unexpected design-to-manual check: %+v", check)
		}
		if covered[check.Subject] {
			t.Fatalf("an operation the fixture names was reported as a gap: %s", check.Subject)
		}
		if _, known := mustBeGaps[check.Subject]; known {
			mustBeGaps[check.Subject] = true
		}
	}
	if manualToDesign != 5 {
		t.Fatalf("manual-to-design checks = %d, want 5: %+v", manualToDesign, envelope.Result.Consistency.Checks)
	}
	for subject, seen := range mustBeGaps {
		if !seen {
			t.Fatalf("order_line gap %q is missing: %+v", subject, envelope.Result.Consistency.Checks)
		}
	}
	if len(envelope.Result.Consistency.GeneratedScenarios) != 1 || !envelope.Result.Consistency.GeneratedScenarios[0].Parsed {
		t.Fatalf("generated scenarios = %+v", envelope.Result.Consistency.GeneratedScenarios)
	}
	if len(envelope.Result.Context.Manuals) != 1 || len(envelope.Result.Context.Manuals[0].ProseMentions) != 2 || len(envelope.Result.Context.RefusalPolicy) == 0 {
		t.Fatalf("context = %+v", envelope.Result.Context)
	}
	if len(envelope.Result.AuthorityLimits) == 0 || len(envelope.Result.NotEvaluated) == 0 {
		t.Fatalf("limits = %v / notEvaluated = %v", envelope.Result.AuthorityLimits, envelope.Result.NotEvaluated)
	}
}

func TestOperationsManualCommandFailsClosedOnMissingArguments(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out, "", operationsManualWorkspace, "", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	var envelope struct {
		SchemaVersion string      `json:"schemaVersion"`
		OK            bool        `json:"ok"`
		Error         *cliFailure `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("failure envelope = %+v", envelope)
	}
	if envelope.SchemaVersion != "tei.cli.operations-manual/v0" {
		t.Fatalf("schemaVersion = %q", envelope.SchemaVersion)
	}
}

// TestGeneratedScenarioIsAcceptedByTheScenarioCLI closes the loop between the
// generator and the existing scenario reader: the markdown the command proposes
// is translated and statically verified by the real CLI. The verification is
// canonical pattern resolution only; it is not a database, Auth, Command or Web
// run, and it is not evidence that the manual's expectation held in practice.
func TestGeneratedScenarioIsAcceptedByTheScenarioCLI(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out, operationsManualFixture, operationsManualWorkspace, "", 0)
	if err != nil || code != 0 {
		t.Fatalf("opsManualJSON: code=%d err=%v", code, err)
	}
	var envelope struct {
		Result opsManualValue `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	scenarios := envelope.Result.Consistency.GeneratedScenarios
	if len(scenarios) != 1 || !scenarios[0].Parsed || scenarios[0].Markdown == "" {
		t.Fatalf("generated scenarios = %+v", scenarios)
	}

	dir := t.TempDir()
	markdownPath := filepath.Join(dir, "ops-manual.md")
	if err := os.WriteFile(markdownPath, []byte(scenarios[0].Markdown), 0o600); err != nil {
		t.Fatalf("write markdown: %v", err)
	}
	binary := sharedCLIBinary(t)
	translateOut, err := exec.Command(binary, "scenario", "translate",
		"-scenario-md", markdownPath,
		"-scenario-id", scenarios[0].ScenarioID,
		"-workspace", operationsManualWorkspace,
	).Output()
	if err != nil {
		t.Fatalf("scenario translate: %v", err)
	}
	var scenario struct {
		SchemaVersion string `json:"schemaVersion"`
		ID            string `json:"id"`
		Steps         []struct {
			ID string `json:"id"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(translateOut, &scenario); err != nil {
		t.Fatalf("decode scenario: %v\n%s", err, translateOut)
	}
	if scenario.SchemaVersion != "tei.driver-scenario/v0" || scenario.ID != scenarios[0].ScenarioID || len(scenario.Steps) != len(scenarios[0].Steps) {
		t.Fatalf("translated scenario = %+v", scenario)
	}
	scenarioPath := filepath.Join(dir, "scenario.json")
	if err := os.WriteFile(scenarioPath, translateOut, 0o600); err != nil {
		t.Fatalf("write scenario: %v", err)
	}

	verifyOut, err := exec.Command(binary, "scenario", "verify",
		"-scenario", scenarioPath,
		"-workspace", operationsManualWorkspace,
	).Output()
	if err != nil {
		t.Fatalf("scenario verify: %v", err)
	}
	var verification struct {
		ExecutionMode string `json:"executionMode"`
		Evidence      []struct {
			StepID   string `json:"stepId"`
			Verified bool   `json:"verified"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(verifyOut, &verification); err != nil {
		t.Fatalf("decode verification: %v\n%s", err, verifyOut)
	}
	if verification.ExecutionMode != "static-verification" {
		t.Fatalf("executionMode = %q", verification.ExecutionMode)
	}
	if len(verification.Evidence) != len(scenario.Steps) {
		t.Fatalf("evidence = %+v", verification.Evidence)
	}
	for _, evidence := range verification.Evidence {
		if !evidence.Verified {
			t.Fatalf("step %q was not statically verified", evidence.StepID)
		}
	}
}

// TestOperationsManualCommandReadsTheGovernanceWorkspace exercises the
// governance seam through the CLI: -governance-workspace adds a second read-only
// comparison against the regulation-governance model.
func TestOperationsManualCommandReadsTheGovernanceWorkspace(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out,
		"../../testdata/operations-manual/governance-exception",
		"../../reference/workspace",
		"../../examples/regulation-governance", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, stdout = %s", code, out.String())
	}
	var envelope struct {
		Result opsManualValue `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, out.String())
	}
	if envelope.Result.Governance == nil || len(envelope.Result.Governance.Decisions) != 3 {
		t.Fatalf("governance block = %+v", envelope.Result.Governance)
	}
	context := envelope.Result.Context
	if context.Governance == nil || context.ManualRevision != envelope.Result.Reading.Revision ||
		context.Governance.WorldFingerprint != envelope.Result.Governance.WorldFingerprint ||
		context.Governance.SourceIndexFingerprint != envelope.Result.Governance.SourceIndexFingerprint ||
		context.Governance.ModelRevision != envelope.Result.Governance.ModelRevision ||
		string(context.GovernanceVersionCoverage) != "complete" ||
		string(envelope.Result.Consistency.GovernanceVersionCoverage) != "complete" {
		t.Fatalf("context lost the governance read identity: %+v", context.Governance)
	}
	want := map[string]bool{
		"governance-decision-gap|governance.regulation_applies":      false,
		"unresolved-decision|governance.exception_covers":            false,
		"unresolved-rule|governance.exception.valid_until":           false,
		"manual-without-application|governance-exception-operations": false,
	}
	for _, check := range envelope.Result.Consistency.Checks {
		want[check.Code+"|"+check.Subject] = true
	}
	for subject, seen := range want {
		if !seen {
			t.Fatalf("check %q is missing: %+v", subject, envelope.Result.Consistency.Checks)
		}
	}
	controlCandidates := 0
	for _, candidate := range envelope.Result.Consistency.Candidates {
		if candidate.Kind == opsmanual.CandidateUndeclaredControlStep {
			controlCandidates++
		}
	}
	if controlCandidates != 2 {
		t.Fatalf("control candidates = %d, want 2", controlCandidates)
	}
	for _, code := range envelope.Result.NotEvaluated {
		if code == "governance-not-read" {
			t.Fatalf("notEvaluated claims the governance Workspace was not read: %v", envelope.Result.NotEvaluated)
		}
	}
}

// TestOperationsManualCommandStatesGovernanceNotReadWithoutTheFlag fixes the
// difference between "not read" and "not declared": without the flag the
// decision references are not resolved and the output says why.
func TestOperationsManualCommandStatesGovernanceNotReadWithoutTheFlag(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out,
		"../../testdata/operations-manual/governance-exception",
		"../../reference/workspace", "", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, stdout = %s", code, out.String())
	}
	var envelope struct {
		Result opsManualValue `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if envelope.Result.Governance != nil {
		t.Fatalf("governance block is present although no governance Workspace was read")
	}
	notRead := false
	for _, code := range envelope.Result.NotEvaluated {
		if code == "governance-not-read" {
			notRead = true
		}
	}
	if !notRead {
		t.Fatalf("notEvaluated does not state governance-not-read: %v", envelope.Result.NotEvaluated)
	}
	unresolved := 0
	for _, check := range envelope.Result.Consistency.Checks {
		if check.Code == opsmanual.CheckUnresolvedDecision {
			unresolved++
		}
	}
	if unresolved != 3 {
		t.Fatalf("unresolved decision checks = %d, want 3: %+v", unresolved, envelope.Result.Consistency.Checks)
	}
}
