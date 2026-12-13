package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A model-first plan states a trailing instruction ("re-introspect and
// compare"). The declaration the CLI writes must keep it, validate must accept
// it, and the apply report must not present the prose as an executed statement.
//
// This is the synthetic half of the acceptance: the plan and the declaration are
// produced from a snapshot file and a Workspace copy, so no database is
// connected. The version is never applied here.
func TestAPlannedDeclarationKeepsTheInstructionStep(t *testing.T) {
	t.Setenv("TEI_DATABASE_CREDENTIAL", "postgres://probe-unused")
	cli := buildProductCLI(t)
	dir := t.TempDir()
	workspaceRoot := filepath.Join(dir, "workspace")
	if err := os.CopyFS(workspaceRoot, os.DirFS(filepath.Join("..", "..", "reference", "workspace"))); err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(dir, "snapshot.json")
	if err := os.WriteFile(snapshotPath, []byte(`{"database":"sales_core","tables":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	declPath := filepath.Join(dir, "migration.tei")

	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", snapshotPath,
		"-version", "20261213_030",
		"-plan-source",
		"-plan-out", declPath)

	declaration, err := os.ReadFile(declPath)
	if err != nil {
		t.Fatalf("the declaration was not written: %v", err)
	}
	text := string(declaration)
	if !strings.Contains(text, "    instruction {\n") {
		t.Fatalf("the declaration dropped the plan's instruction step:\n%s", text)
	}
	if !strings.Contains(text, "re-introspect database and compare with desired physical schema") {
		t.Fatalf("the declaration dropped the instruction prose:\n%s", text)
	}
	// The instruction is prose: it must not be rendered as a SQL step.
	if strings.Contains(text, "instruction sql") {
		t.Fatalf("the instruction was rendered as a SQL step:\n%s", text)
	}

	// The written version loads back through the Workspace path a person uses,
	// and validation accepts the instruction step as a legitimate one.
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", snapshotPath,
		"-version", "20261213_030",
		"-write-version")
	validate := runCLI(t, cli, "validate", "-workspace", workspaceRoot)
	// `tei validate` prints a human-readable report whose last line is the
	// verdict word: warnings are allowed, an error is not.
	for _, line := range strings.Split(strings.TrimSpace(validate), "\n") {
		if strings.Contains(line, "error") {
			t.Fatalf("the written version does not validate:\n%s", validate)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(validate), "ok") {
		t.Fatalf("the written version does not validate:\n%s", validate)
	}
	if strings.Contains(validate, "INSTRUCTION") {
		t.Fatalf("validation reports the instruction step as a problem:\n%s", validate)
	}

	// A report-only apply resolves the connection and names the statements it
	// would run. The instruction is not one of them.
	report := runCLI(t, cli,
		"migration-apply",
		"-workspace", workspaceRoot,
		"-version", "20261213_030",
		"-instance", "sales_core.dev")
	if strings.Contains(report, "re-introspect database and compare") {
		t.Fatalf("the apply report presents the instruction as something it runs:\n%s", report)
	}
	var envelope struct {
		Result struct {
			Statements []string `json:"statements"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(report), &envelope); err != nil {
		t.Fatalf("the apply report is not JSON: %v\n%s", err, report)
	}
	if len(envelope.Result.Statements) == 0 {
		t.Fatalf("the report carries no statement, so it cannot show what the instruction is not:\n%s", report)
	}
	for _, statement := range envelope.Result.Statements {
		if strings.TrimSpace(statement) == "" {
			t.Fatalf("the report carries an empty statement: %#v", envelope.Result.Statements)
		}
	}

	// The JSON plan carries the same definition, instruction step included, and
	// the plan path must not execute the prose either.
	planPath := filepath.Join(dir, "plan.json")
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", snapshotPath,
		"-version", "20261213_030",
		"-plan-out", planPath)
	planRaw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatalf("the plan was not written: %v", err)
	}
	var plan struct {
		Steps []struct {
			Kind        string `json:"kind"`
			Description string `json:"description,omitempty"`
		} `json:"steps"`
	}
	if err := json.Unmarshal(planRaw, &plan); err != nil {
		t.Fatalf("the plan is not JSON: %v", err)
	}
	var instructionSteps int
	for _, step := range plan.Steps {
		if step.Kind == "instruction" {
			instructionSteps++
		}
	}
	if instructionSteps != 1 {
		t.Fatalf("the plan carries %d instruction step(s), want 1: %s", instructionSteps, planRaw)
	}

	planReport := runCLI(t, cli,
		"migration-apply",
		"-plan", planPath,
		"-confirm", "sales_core")
	if strings.Contains(planReport, "re-introspect database and compare") {
		t.Fatalf("the plan-path apply report presents the instruction as something it runs:\n%s", planReport)
	}
	var planEnvelope struct {
		OK     bool `json:"ok"`
		Result struct {
			Statements []string `json:"statements"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(planReport), &planEnvelope); err != nil {
		t.Fatalf("the plan-path report is not JSON: %v\n%s", err, planReport)
	}
	if !planEnvelope.OK || len(planEnvelope.Result.Statements) == 0 {
		t.Fatalf("the plan path does not report the statements it would run:\n%s", planReport)
	}
}
