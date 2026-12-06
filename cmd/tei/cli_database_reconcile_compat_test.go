package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The reconcile command answers two questions at once: what the migration
// history says, and whether an old consumer survives the schema change. The
// expectations here are written from the second question.

func writeReconcileJSONFile(t *testing.T, dir, name string, value any) string {
	t.Helper()
	path := filepath.Join(dir, name)
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	// Write without a BOM: the CLI's decoders do not skip one here.
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestDatabaseReconcileReportsCompatibilityWithoutObservation(t *testing.T) {
	binary := buildCLIForChangeClass(t)
	dir := t.TempDir()

	// The actual snapshot names a table the workspace does not declare, so the
	// diff has a real change to judge.
	actual := map[string]any{
		"database": "sales_core",
		"tables": []any{map[string]any{
			"schema": "public", "name": "orders", "kind": "table",
			"columns": []any{
				map[string]any{"name": "order_id", "physicalType": "pg_catalog.int8", "nullable": false},
				map[string]any{"name": "legacy_note", "physicalType": "pg_catalog.text", "nullable": true},
			},
			"primaryKey": []string{"order_id"},
		}},
	}
	history := map[string]any{
		"database": "sales_core",
		"tool":     "native",
		"entries":  []any{},
	}

	var stdout, stderr bytes.Buffer
	cmd := reconcileCommand(t, binary, dir, actual, history)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("database-reconcile failed: %v\nstderr=%s", err, stderr.String())
	}

	var result struct {
		Compatibility struct {
			Verdict        string   `json:"verdict"`
			Reason         string   `json:"reason"`
			NotEstablished []string `json:"notEstablished"`
			Classification struct {
				Assessments []struct {
					Class string `json:"class"`
				} `json:"assessments"`
			} `json:"classification"`
		} `json:"compatibility"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	if result.Compatibility.Verdict == "" {
		t.Fatalf("the reconciliation carries no compatibility verdict: %s", stdout.String())
	}
	// Without an observation this run cannot say an old consumer survives: the
	// unknown changes must not be reported as compatible.
	if result.Compatibility.Verdict == "compatible" {
		t.Fatalf("a run that never observed existing rows reported compatible: %+v", result.Compatibility)
	}
	if len(result.Compatibility.NotEstablished) == 0 {
		t.Fatal("the verdict does not state what it did not establish")
	}
	if len(result.Compatibility.Classification.Assessments) == 0 {
		t.Fatal("the verdict carries no per-change judgement")
	}
}

func TestDatabaseReconcileCompatibilityChangesWithObservation(t *testing.T) {
	binary := buildCLIForChangeClass(t)
	dir := t.TempDir()

	// The actual snapshot drops the note column the workspace declares, which
	// is a contract change whatever the existing rows are.
	actual := map[string]any{
		"database": "sales_core",
		"tables": []any{map[string]any{
			"schema": "public", "name": "orders", "kind": "table",
			"columns": []any{
				map[string]any{"name": "order_id", "physicalType": "pg_catalog.int8", "nullable": false},
			},
			"primaryKey": []string{"order_id"},
		}},
	}
	history := map[string]any{"database": "sales_core", "tool": "native", "entries": []any{}}

	var stdout, stderr bytes.Buffer
	cmd := reconcileCommand(t, binary, dir, actual, history)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("database-reconcile failed: %v\nstderr=%s", err, stderr.String())
	}
	var result struct {
		Compatibility struct {
			Verdict string `json:"verdict"`
			Reason  string `json:"reason"`
		} `json:"compatibility"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if result.Compatibility.Verdict == "no-changes" {
		t.Fatalf("the run judged no change although the workspace and the snapshot differ: %s", stdout.String())
	}
}

func TestDatabaseReconcileRefusesAForeignObservation(t *testing.T) {
	binary := buildCLIForChangeClass(t)
	dir := t.TempDir()
	actual := map[string]any{
		"database": "sales_core",
		"tables":   []any{},
	}
	history := map[string]any{"database": "sales_core", "tool": "native", "entries": []any{}}
	observation := map[string]any{
		"snapshot": map[string]any{"database": "other_core", "tables": []any{}},
	}

	var stdout, stderr bytes.Buffer
	cmd := reconcileCommandWithObservation(t, binary, dir, actual, history, observation)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err == nil {
		t.Fatalf("an observation of another database was accepted: %s", stdout.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("other_core")) {
		t.Fatalf("the refusal does not name the foreign database: %s", stderr.String())
	}
}

func reconcileCommand(t *testing.T, binary, dir string, actual, history any) *exec.Cmd {
	t.Helper()
	return reconcileCommandWithObservation(t, binary, dir, actual, history, nil)
}

func reconcileCommandWithObservation(t *testing.T, binary, dir string, actual, history, observation any) *exec.Cmd {
	t.Helper()
	args := []string{
		"database-reconcile",
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", writeReconcileJSONFile(t, dir, "actual.json", actual),
		"-history", writeReconcileJSONFile(t, dir, "history.json", history),
	}
	if observation != nil {
		args = append(args, "-observation", writeReconcileJSONFile(t, dir, "observation.json", observation))
	}
	return exec.Command(binary, args...)
}
