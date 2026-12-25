package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	jobflow "tei/tools/reference-job-workflow"
)

// TestOperateCLITextNamesPendingSteps pins that `operate` shows the same
// lookup targets as `status` in its text answer, not only in JSON.
func TestOperateCLITextNamesPendingSteps(t *testing.T) {
	journalPath := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := jobflow.OpenJournal(journalPath)
	if err := journal.Append(jobflow.RunRecord{
		SchemaVersion: jobflow.JournalSchemaVersion, RunKey: "operate-needs-lookup",
		SpecID: "job", SpecRevision: "1", Attempt: 1, StartedAt: time.Now(),
		Verdict: jobflow.VerdictFailed,
		Steps: []jobflow.StepRecord{
			{ID: "done", Status: jobflow.StepSucceeded},
			{ID: "unknown", Status: jobflow.StepUnknown},
			{ID: "delegated", Status: jobflow.StepDelegated},
		},
	}); err != nil {
		t.Fatal(err)
	}

	var textOut, textErr bytes.Buffer
	if code := run([]string{"operate", "-journal", journalPath}, &textOut, &textErr); code != 0 {
		t.Fatalf("operate exit code %d: %s", code, textErr.String())
	}
	if !strings.Contains(textOut.String(), "resolve=unknown,delegated") {
		t.Fatalf("operate text does not name the steps needing a lookup: %s", textOut.String())
	}

	var jsonOut, jsonErr bytes.Buffer
	if code := run([]string{"operate", "-journal", journalPath, "-json"}, &jsonOut, &jsonErr); code != 0 {
		t.Fatalf("operate -json exit code %d: %s", code, jsonErr.String())
	}
	var report struct {
		Runs []struct {
			RunKey       string   `json:"runKey"`
			PendingSteps []string `json:"pendingSteps"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &report); err != nil {
		t.Fatalf("decode the operate JSON: %v", err)
	}
	if len(report.Runs) != 1 || strings.Join(report.Runs[0].PendingSteps, ",") != "unknown,delegated" {
		t.Fatalf("operate JSON runs=%+v", report.Runs)
	}
}
