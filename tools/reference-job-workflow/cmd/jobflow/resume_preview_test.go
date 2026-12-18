package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestResumePreviewHelper is the child process of the setup run: it fails
// unless the marker exists, so the first attempt ends with an unknown effect.
func TestResumePreviewHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_HELPER") != "1" {
		t.Skip("helper process")
	}
	marker := os.Getenv("JOBFLOW_HELPER_MARKER")
	if _, err := os.Stat(marker); err != nil {
		fmt.Fprintln(os.Stderr, "marker absent")
		os.Exit(1)
	}
	os.Exit(0)
}

// TestResumePreviewCLIReadsTheSameDecision pins the CLI entry for
// `resume -dry-run`: it must name the lookup target, return the refusal exit
// code, and show a restart after the operator resolves the step. It must not
// write a new journal record.
func TestResumePreviewCLIReadsTheSameDecision(t *testing.T) {
	directory := t.TempDir()
	marker := filepath.Join(directory, "absent-marker")
	body := fmt.Sprintf(`{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "preview-cli",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "preview-cli-one"},
  "steps": [{"id":"once","kind":"command","program":%q,"args":["-test.run=TestResumePreviewHelper"],
    "env":{"JOBFLOW_HELPER":"1","JOBFLOW_HELPER_MARKER":%q}}]
}`, os.Args[0], marker)
	specPath := filepath.Join(directory, "spec.json")
	if err := os.WriteFile(specPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	journalPath := filepath.Join(directory, "journal.jsonl")
	var runOut, runErr bytes.Buffer
	if code := run([]string{"run", "-spec", specPath, "-journal", journalPath, "-run-dir-root", filepath.Join(directory, "runs")}, &runOut, &runErr); code != 3 {
		t.Fatalf("setup run exit code %d; want 3 (failed attempt): %s / %s", code, runOut.String(), runErr.String())
	}
	before, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}

	var previewOut, previewErr bytes.Buffer
	if code := run([]string{"resume", "-dry-run", "-spec", specPath, "-journal", journalPath, "-json"}, &previewOut, &previewErr); code != 3 {
		t.Fatalf("unresolved preview exit code %d; want 3: %s", code, previewErr.String())
	}
	var report struct {
		Verdict string   `json:"verdict"`
		Pending []string `json:"pendingResolutions"`
		Details []struct {
			StepID   string `json:"stepId"`
			Status   string `json:"status"`
			ExitCode *int   `json:"exitCode"`
		} `json:"pendingDetails"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(previewOut.Bytes(), &report); err != nil {
		t.Fatalf("decode the preview JSON: %v", err)
	}
	if report.Verdict != "refused" || report.Error == nil || report.Error.Code != "EFFECT_UNKNOWN" {
		t.Fatalf("unresolved preview report=%+v", report)
	}
	if got := strings.Join(report.Pending, ","); got != "once" {
		t.Fatalf("pending=%q; want the unresolved step id", got)
	}
	if len(report.Details) != 1 || report.Details[0].StepID != "once" || report.Details[0].Status != "unknown" || report.Details[0].ExitCode == nil {
		t.Fatalf("pendingDetails=%+v; want the recorded lookup target", report.Details)
	}

	var resolvedOut, resolvedErr bytes.Buffer
	if code := run([]string{"resume", "-dry-run", "-spec", specPath, "-journal", journalPath, "-resolve", "once=not-applied", "-json"}, &resolvedOut, &resolvedErr); code != 0 {
		t.Fatalf("resolved preview exit code %d: %s", code, resolvedErr.String())
	}
	var resolved struct {
		Verdict string   `json:"verdict"`
		Restart []string `json:"restart"`
	}
	if err := json.Unmarshal(resolvedOut.Bytes(), &resolved); err != nil {
		t.Fatalf("decode the resolved preview JSON: %v", err)
	}
	if resolved.Verdict != "would-resume" || strings.Join(resolved.Restart, ",") != "once" {
		t.Fatalf("resolved preview report=%+v", resolved)
	}

	after, err := os.ReadFile(journalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a resume preview wrote to the journal; it must be read-only")
	}
}
