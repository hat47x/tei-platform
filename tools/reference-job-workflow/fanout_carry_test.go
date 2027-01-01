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

// TestJobflowFanoutFailHelper always fails, so a dependent step leaves an
// unknown effect and the resume has to carry the earlier fan-out step.
func TestJobflowFanoutFailHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_FANOUT_FAIL_HELPER") != "1" {
		t.Skip("helper process")
	}
	fmt.Fprintln(os.Stderr, "fanout carry test: the dependent step fails")
	os.Exit(1)
}

func fanoutCarrySpec(t *testing.T, directory, itemsPath, logPath string) string {
	t.Helper()
	body := map[string]any{
		"schemaVersion": SchemaVersion,
		"id":            "fanout-carry",
		"revision":      "1",
		"runKey":        map[string]any{"source": "fixed", "value": "fanout-carry-one"},
		"steps": []any{
			map[string]any{
				"id":            "items",
				"kind":          KindFanout,
				"program":       os.Args[0],
				"args":          []string{"-test.run=TestJobflowFanoutHelper"},
				"itemsFile":     itemsPath,
				"itemsParallel": 2,
				"env": map[string]string{
					"JOBFLOW_FANOUT_HELPER": "1",
					"JOBFLOW_FANOUT_LOG":    logPath,
				},
			},
			map[string]any{
				"id":        "after",
				"kind":      KindCommand,
				"program":   os.Args[0],
				"args":      []string{"-test.run=TestJobflowFanoutFailHelper"},
				"dependsOn": []string{"items"},
				"env":       map[string]string{"JOBFLOW_FANOUT_FAIL_HELPER": "1"},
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

func firstFanoutItemStdout(t *testing.T, report RunReport) string {
	t.Helper()
	aggregatePath := filepath.Join(report.RunDir, "steps", "items", "items.json")
	raw, err := os.ReadFile(aggregatePath)
	if err != nil {
		t.Fatal(err)
	}
	var aggregate FanoutItemsReport
	if err := json.Unmarshal(raw, &aggregate); err != nil {
		t.Fatal(err)
	}
	if len(aggregate.Items) == 0 || aggregate.Items[0].Stdout.Path == "" {
		t.Fatalf("aggregate has no item stdout: %+v", aggregate.Items)
	}
	return aggregate.Items[0].Stdout.Path
}

func TestResumeRefusesACarriedFanoutWithAChangedItemStream(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	writeFanoutItems(t, itemsPath, []string{"p1", "p2"})
	specPath := fanoutCarrySpec(t, directory, itemsPath, logPath)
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
		t.Fatalf("first verdict=%s; want the dependent step to fail", first.Verdict)
	}
	itemsStep, ok := findFanoutStepRecord(first, "items")
	if !ok || itemsStep.Status != StepSucceeded {
		t.Fatalf("fanout step was not recorded succeeded: %+v", first.Steps)
	}
	streamPath := firstFanoutItemStdout(t, first)
	if err := os.WriteFile(streamPath, []byte("changed item stdout\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"after": "not-applied"}
	_, resumeErr := Run(context.Background(), resumed)
	if resumeErr == nil || !strings.Contains(resumeErr.Error(), "fanout item 0 stdout changed") {
		t.Fatalf("resume carried a changed fanout item stream: %v", resumeErr)
	}
	if !strings.Contains(resumeErr.Error(), "OUTPUT_CHANGED") && !strings.Contains(resumeErr.Error(), "not carried") {
		t.Fatalf("resume error does not name the carry refusal: %v", resumeErr)
	}
}

func TestResumeCarriesACleanFanoutAndContinues(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	writeFanoutItems(t, itemsPath, []string{"p1", "p2"})
	specPath := fanoutCarrySpec(t, directory, itemsPath, logPath)
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatalf("first run: %v", err)
	}
	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"after": "not-applied"}
	second, err := Run(context.Background(), resumed)
	if err != nil {
		t.Fatalf("resume with clean fanout evidence was refused: %v", err)
	}
	if second.Attempt != 2 || second.Verdict != VerdictFailed {
		t.Fatalf("resume attempt=%d verdict=%s; the dependent helper still fails by design", second.Attempt, second.Verdict)
	}
	for _, step := range second.Steps {
		if step.ID == "items" && step.Status != StepSucceeded {
			t.Fatalf("the fanout step was not carried: %+v", step)
		}
	}
}

func findFanoutStepRecord(report RunReport, id string) (StepRecord, bool) {
	for _, step := range report.Steps {
		if step.ID == id {
			return step, true
		}
	}
	return StepRecord{}, false
}
