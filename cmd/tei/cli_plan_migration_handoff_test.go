package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database/migration"
)

// planMigrationCLI builds the command's own binary and returns its path. The
// handoff this test checks is two invocations of the product binary, so it is
// built rather than called in process.
func planMigrationCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "tei-plan-test")
	if runtimeIsWindows() {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "."
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the CLI: %v\n%s", err, output)
	}
	return binary
}

// runtimeIsWindows is a variable so the test does not import runtime for one
// comparison; it is set once.
var runtimeIsWindows = func() bool { return os.PathSeparator == '\\' }

// plan-migration writes a Definition where it was told to, and migration-apply
// reads that file back. The expected statement count comes from the plan the
// producer wrote, not from the consumer's report.
//
// This is the handoff a caller performs to run a migration from the CLI alone:
// without -plan-out the plan exists only on stdout, and a shell that redirects
// it can write an encoding the consumer refuses (PowerShell's ">" writes
// UTF-16LE on Windows).
func TestPlanMigrationHandsItsPlanToMigrationApply(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	binary := planMigrationCLI(t)
	dir := t.TempDir()
	// An empty observation: the plan is "create everything this Workspace
	// declares". The snapshot is written here, so its encoding is this
	// test's, not a shell's.
	actualPath := filepath.Join(dir, "actual.json")
	if err := os.WriteFile(actualPath, []byte(`{"database":"sales_core","tables":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	planPath := filepath.Join(dir, "plan.json")

	produce := exec.Command(binary, "plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", actualPath,
		"-version", "1",
		"-plan-out", planPath,
	)
	produce.Env = os.Environ()
	if output, err := produce.CombinedOutput(); err != nil {
		t.Fatalf("plan-migration: %v\n%s", err, output)
	}
	// The file is UTF-8 JSON beginning with "{" — a shell redirection would
	// have written a byte order mark and the consumer would refuse it.
	raw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatalf("plan-migration wrote no plan file: %v", err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		t.Fatalf("the plan file does not begin with a JSON object: %q", string(raw[:1]))
	}
	var definition migration.Definition
	if err := json.Unmarshal(raw, &definition); err != nil {
		t.Fatalf("the plan file is not a Definition: %v", err)
	}
	if definition.ID != "1" || string(definition.Database) != "sales_core" {
		t.Fatalf("the plan names %q on %q", definition.ID, definition.Database)
	}
	if len(definition.Realizations) != 1 || len(definition.Realizations[0].Statements) == 0 {
		t.Fatalf("the plan carries no statements: %+v", definition.Realizations)
	}
	planned := len(definition.Realizations[0].Statements)

	// The consumer reads the same file and reports the same statements. It is
	// run without -apply, so nothing is connected to and nothing changes.
	consume := exec.Command(binary, "migration-apply",
		"-plan", planPath,
		"-confirm", "sales_core",
	)
	consume.Env = os.Environ()
	output, err := consume.CombinedOutput()
	if err != nil {
		t.Fatalf("migration-apply could not read the plan its own producer wrote: %v\n%s", err, output)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			Applied    bool     `json:"applied"`
			Statements []string `json:"statements"`
		} `json:"result"`
	}
	if err := json.Unmarshal(output, &envelope); err != nil {
		t.Fatalf("migration-apply did not write one envelope: %v\n%s", err, output)
	}
	if !envelope.OK {
		t.Fatalf("migration-apply refused the plan: %s", output)
	}
	if envelope.Result.Applied {
		t.Fatal("a run without -apply reported that it applied the plan")
	}
	if len(envelope.Result.Statements) != planned {
		t.Fatalf("the consumer sees %d statements, the plan declared %d",
			len(envelope.Result.Statements), planned)
	}
}

// Without -plan-out the plan still goes to stdout, so a caller that already
// redirects correctly is not forced to use the flag.
func TestPlanMigrationStillWritesToStdout(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	binary := planMigrationCLI(t)
	dir := t.TempDir()
	actualPath := filepath.Join(dir, "actual.json")
	if err := os.WriteFile(actualPath, []byte(`{"database":"sales_core","tables":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	produce := exec.Command(binary, "plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", actualPath,
		"-version", "1",
	)
	output, err := produce.CombinedOutput()
	if err != nil {
		t.Fatalf("plan-migration: %v\n%s", err, output)
	}
	var definition migration.Definition
	if err := json.Unmarshal(output, &definition); err != nil {
		t.Fatalf("stdout is not a Definition: %v\n%s", err, output)
	}
	if len(definition.Realizations) != 1 || len(definition.Realizations[0].Statements) == 0 {
		t.Fatalf("stdout carries no statements: %+v", definition.Realizations)
	}
	_ = strings.TrimSpace("")
}
