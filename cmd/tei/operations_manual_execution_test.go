package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The generated scenarios are executed through the real CLI: the plan the
// scenario generator writes is the command list a caller would run, and each
// command is executed here. The execution is the pinned static path
// (executionMode "generated-pinned", evidenceNature
// "canonical-pattern-resolution-only"); no database, Auth, Command or Web E2E
// runs, and that limit is asserted, not assumed.

type scenarioPlan struct {
	SchemaVersion string `json:"schemaVersion"`
	ScenarioID    string `json:"scenarioId"`
	ScenarioSHA   string `json:"scenarioSha256"`
	WorldSHA      string `json:"worldSha256"`
	Commands      []struct {
		StepID string   `json:"stepId"`
		Argv   []string `json:"argv"`
	} `json:"commands"`
}

type scenarioRunResult struct {
	ExecutionMode     string `json:"executionMode"`
	Scope             string `json:"scope"`
	SelectedStepCount int    `json:"selectedStepCount"`
	Evidence          []struct {
		StepID         string `json:"stepId"`
		Operation      string `json:"operation"`
		Pattern        string `json:"pattern"`
		Verified       bool   `json:"verified"`
		EvidenceNature string `json:"evidenceNature"`
	} `json:"evidence"`
}

// TestGeneratedScenariosExecuteThroughThePinnedCLIPlan closes the gap between
// "the scenario parsed" and "the generated test runs": the scenario is
// translated, a CLI plan is generated, and every planned command is executed.
func TestGeneratedScenariosExecuteThroughThePinnedCLIPlan(t *testing.T) {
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
	if len(scenarios) != 1 || !scenarios[0].Parsed {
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
	scenarioPath := filepath.Join(dir, "scenario.json")
	if err := os.WriteFile(scenarioPath, translateOut, 0o600); err != nil {
		t.Fatalf("write scenario: %v", err)
	}

	generateOut, err := exec.Command(binary, "scenario", "generate",
		"-scenario", scenarioPath,
		"-workspace", operationsManualWorkspace,
	).Output()
	if err != nil {
		t.Fatalf("scenario generate: %v", err)
	}
	var plan scenarioPlan
	if err := json.Unmarshal(generateOut, &plan); err != nil {
		t.Fatalf("decode plan: %v\n%s", err, generateOut)
	}
	if plan.SchemaVersion != "tei.cli-scenario-plan/v0" {
		t.Fatalf("plan schemaVersion = %q", plan.SchemaVersion)
	}
	if plan.ScenarioID != scenarios[0].ScenarioID {
		t.Fatalf("plan scenarioId = %q, want %q", plan.ScenarioID, scenarios[0].ScenarioID)
	}
	for _, pin := range []string{plan.ScenarioSHA, plan.WorldSHA} {
		if pin == "" {
			t.Fatalf("plan pins are empty: %+v", plan)
		}
	}
	if len(plan.Commands) != len(scenarios[0].Steps) {
		t.Fatalf("plan commands = %d, want one per generated step (%d)", len(plan.Commands), len(scenarios[0].Steps))
	}

	wantStepIDs := make([]string, 0, len(scenarios[0].Steps))
	for _, step := range scenarios[0].Steps {
		wantStepIDs = append(wantStepIDs, step.ScenarioStepID)
	}
	sort.Strings(wantStepIDs)
	gotStepIDs := make([]string, 0, len(plan.Commands))
	for _, command := range plan.Commands {
		gotStepIDs = append(gotStepIDs, command.StepID)
	}
	sort.Strings(gotStepIDs)
	if strings.Join(gotStepIDs, ",") != strings.Join(wantStepIDs, ",") {
		t.Fatalf("plan steps = %v, want %v", gotStepIDs, wantStepIDs)
	}

	for _, command := range plan.Commands {
		runOut, err := exec.Command(binary, command.Argv[1:]...).Output()
		if err != nil {
			t.Fatalf("scenario run %s: %v", command.StepID, err)
		}
		var result scenarioRunResult
		if err := json.Unmarshal(runOut, &result); err != nil {
			t.Fatalf("decode run result for %s: %v\n%s", command.StepID, err, runOut)
		}
		if result.ExecutionMode != "generated-pinned" {
			t.Fatalf("executionMode = %q, want generated-pinned", result.ExecutionMode)
		}
		if result.SelectedStepCount != 1 {
			t.Fatalf("selectedStepCount = %d, want 1 for step %s", result.SelectedStepCount, command.StepID)
		}
		if len(result.Evidence) != 1 || result.Evidence[0].StepID != command.StepID {
			t.Fatalf("evidence = %+v for step %s", result.Evidence, command.StepID)
		}
		evidence := result.Evidence[0]
		if !evidence.Verified || evidence.EvidenceNature != "canonical-pattern-resolution-only" {
			t.Fatalf("evidence for %s = %+v, want verified canonical-pattern-resolution-only", command.StepID, evidence)
		}
		// The expected behavior is the static pattern resolution. The manual's
		// "ok" for this step is satisfied in that scope only; the DB/Auth/
		// Command/Web E2E difference is not observed, and the run states it.
		if !strings.Contains(result.Scope, "no Auth/Command/Web E2E") {
			t.Fatalf("scope does not state the limit for %s: %q", command.StepID, result.Scope)
		}
	}
}
