package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestJobflowFanoutEmitItemsHelper writes the item set an earlier step
// declares. The fan-out step then reads it at run time, so the task list can be
// produced by the workflow itself instead of being fixed in the definition.
func TestJobflowFanoutEmitItemsHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_EMIT_ITEMS_HELPER") != "1" {
		t.Skip("helper process")
	}
	path := os.Getenv("JOBFLOW_EMIT_ITEMS_PATH")
	body := os.Getenv("JOBFLOW_EMIT_ITEMS_BODY")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(0)
}

func dynamicFanoutSpec(t *testing.T, directory, itemsPath, logPath, itemsBody string) string {
	t.Helper()
	body := map[string]any{
		"schemaVersion": SchemaVersion,
		"id":            "fanout-dynamic",
		"revision":      "1",
		"runKey":        map[string]any{"source": "fixed", "value": "fanout-dynamic-one"},
		"steps": []any{
			map[string]any{
				"id":      "emit",
				"kind":    KindCommand,
				"program": os.Args[0],
				"args":    []string{"-test.run=TestJobflowFanoutEmitItemsHelper"},
				"env": map[string]string{
					"JOBFLOW_EMIT_ITEMS_HELPER": "1",
					"JOBFLOW_EMIT_ITEMS_PATH":   itemsPath,
					"JOBFLOW_EMIT_ITEMS_BODY":   itemsBody,
				},
				"outputs": []any{map[string]any{"name": "items", "path": itemsPath}},
			},
			map[string]any{
				"id":            "items",
				"kind":          KindFanout,
				"program":       os.Args[0],
				"args":          []string{"-test.run=TestJobflowFanoutHelper"},
				"itemsFile":     itemsPath,
				"itemsParallel": 2,
				"dependsOn":     []string{"emit"},
				"env": map[string]string{
					"JOBFLOW_FANOUT_HELPER": "1",
					"JOBFLOW_FANOUT_LOG":    logPath,
				},
			},
		},
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "spec.json")
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestFanoutReadsItemSetProducedByAnEarlierStep pins that a fan-out step can be
// fed by a previous step at run time, and that the shared artifact directory
// keeps the item set readable in the resumed attempt.
func TestFanoutReadsItemSetProducedByAnEarlierStep(t *testing.T) {
	directory := t.TempDir()
	// The item set is produced by the workflow, not fixed in the definition. The
	// artifact directory is shared across attempts, so the emitted file also
	// survives into a resume.
	itemsPath := "{{artifactDir}}/items.json"
	logPath := filepath.Join(directory, "items.log")
	itemsBody := `[{"payload":"p1"},{"payload":"bad","fail":"once"},{"payload":"p3"},{"payload":"p4"}]`
	specPath := dynamicFanoutSpec(t, directory, itemsPath, logPath, itemsBody)
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	first, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.Verdict != VerdictFailed {
		t.Fatalf("first verdict=%s; want the once-failing item to leave an unknown effect", first.Verdict)
	}
	itemsStep, ok := findFanoutStepRecord(first, "items")
	if !ok || itemsStep.Status != StepUnknown {
		t.Fatalf("fanout step status=%+v; want unknown", first.Steps)
	}
	joined := strings.Join(itemsStep.Diagnostics, " ")
	if !strings.Contains(joined, "items-total:4") || !strings.Contains(joined, "items-unknown:1") {
		t.Fatalf("dynamic fan-out did not read the emitted item set: %s", joined)
	}

	// The emitted item file itself is verified evidence of the emit step, and
	// the fan-out step reruns only after the operator resolves its effect.
	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"items": "not-applied"}
	second, err := Run(context.Background(), resumed)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if second.Verdict != VerdictComplete || second.Attempt != 2 {
		t.Fatalf("resume attempt=%d verdict=%s", second.Attempt, second.Verdict)
	}
	itemsStep, ok = findFanoutStepRecord(second, "items")
	if !ok || itemsStep.Status != StepSucceeded {
		t.Fatalf("resumed fanout step=%+v", itemsStep)
	}
	joined = strings.Join(itemsStep.Diagnostics, " ")
	if !strings.Contains(joined, "items-succeeded:4") {
		t.Fatalf("resumed dynamic fan-out did not process all items: %s", joined)
	}
}
