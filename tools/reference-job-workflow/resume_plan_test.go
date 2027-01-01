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

func resumePreviewSpec(t *testing.T, id, step string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	body := fmt.Sprintf(`{"schemaVersion":%q,"id":%q,"revision":"1","runKey":{"source":"fixed","value":"preview-one"},"steps":[%s]}`, SchemaVersion, id, step)
	path := writeSpec(t, dir, "spec.json", body)
	return dir, path
}

func TestPreviewResumeNamesPendingResolutionsAndRestarts(t *testing.T) {
	directory, specPath := resumePreviewSpec(t, "preview-fail", fmt.Sprintf(
		`{"id":"once","kind":"command","program":%q,"args":["-test.run=TestJobflowCommandHelper"],"env":{"JOBFLOW_HELPER":"1","JOBFLOW_HELPER_MARKER":%q}}`,
		os.Args[0], filepath.Join(t.TempDir(), "absent-marker")))
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	first, err := Run(context.Background(), options)
	if err != nil || first.Verdict != VerdictFailed {
		t.Fatalf("setup run: err=%v verdict=%s", err, first.Verdict)
	}

	// Without a lookup the preview must say which step needs it, not silently
	// plan to rerun the step.
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || preview.OK || preview.Verdict != VerdictRefused {
		t.Fatalf("preview without a resolution did not refuse: report=%+v err=%v", preview, previewErr)
	}
	if got := strings.Join(preview.Pending, ","); got != "once" {
		t.Fatalf("preview pending=%q; want the unresolved step id", got)
	}
	if preview.Error == nil || preview.Error.Code != "EFFECT_UNKNOWN" {
		t.Fatalf("preview error=%+v; want EFFECT_UNKNOWN", preview.Error)
	}

	// not-applied plans a restart of the step and no pending lookups.
	restarted := options
	restarted.Resolutions = map[string]string{"once": "not-applied"}
	preview, previewErr = PreviewResume(restarted)
	if previewErr != nil || !preview.OK || preview.Verdict != "would-resume" {
		t.Fatalf("not-applied preview: report=%+v err=%v", preview, previewErr)
	}
	if preview.NextAttempt != 2 {
		t.Fatalf("next attempt=%d; want 2", preview.NextAttempt)
	}
	if got := strings.Join(preview.Restart, ","); got != "once" {
		t.Fatalf("restart=%q; want once", got)
	}
	if len(preview.Pending) != 0 {
		t.Fatalf("pending=%v after a resolution", preview.Pending)
	}

	// applied plans to carry the step. This step declares no output, so no
	// output evidence is required.
	carried := options
	carried.Resolutions = map[string]string{"once": "applied"}
	preview, previewErr = PreviewResume(carried)
	if previewErr != nil || !preview.OK {
		t.Fatalf("applied preview: report=%+v err=%v", preview, previewErr)
	}
	if got := strings.Join(preview.Carried, ","); got != "once" {
		t.Fatalf("carried=%q; want once", got)
	}
}

func TestPreviewResumeRefusesACompletedRunAndANewRunHasNoPrior(t *testing.T) {
	directory, specPath := resumePreviewSpec(t, "preview-complete", `{"id":"done","kind":"command","program":"go","args":["version"]}`)
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || preview.OK || preview.Error == nil || preview.Error.Code != "RUN_COMPLETED" {
		t.Fatalf("completed run preview: report=%+v err=%v", preview, previewErr)
	}

	fresh := options
	fresh.JournalPath = filepath.Join(t.TempDir(), "fresh.jsonl")
	preview, previewErr = PreviewResume(fresh)
	if previewErr != nil || !preview.OK || preview.Verdict != "no-prior-attempt" || preview.NextAttempt != 1 {
		t.Fatalf("fresh run preview: report=%+v err=%v", preview, previewErr)
	}
}

// TestJobflowUnknownOutputHelper writes the declared output and then exits
// non-zero, so the run records an unknown effect with real output evidence.
func TestJobflowUnknownOutputHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_UNKNOWN_OUTPUT_HELPER") != "1" {
		t.Skip("helper process")
	}
	path := os.Getenv("JOBFLOW_UNKNOWN_OUTPUT_PATH")
	if err := os.WriteFile(path, []byte("observed\n"), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	os.Exit(1)
}

func TestPreviewResumeDetailCarriesTheObservationsToLookUp(t *testing.T) {
	outputPath := filepath.Join(t.TempDir(), "result.txt")
	directory, specPath := resumePreviewSpec(t, "preview-detail", fmt.Sprintf(
		`{"id":"once","kind":"command","program":%q,"args":["-test.run=TestJobflowUnknownOutputHelper"],"env":{"JOBFLOW_UNKNOWN_OUTPUT_HELPER":"1","JOBFLOW_UNKNOWN_OUTPUT_PATH":%q},"outputs":[{"name":"result","path":%q}]}`,
		os.Args[0], outputPath, outputPath))
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	first, err := Run(context.Background(), options)
	if err != nil || first.Verdict != VerdictFailed {
		t.Fatalf("setup run: err=%v verdict=%s", err, first.Verdict)
	}
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || preview.OK {
		t.Fatalf("preview did not refuse: report=%+v err=%v", preview, previewErr)
	}
	if len(preview.PendingDetail) != 1 {
		t.Fatalf("pending detail=%+v; want one entry", preview.PendingDetail)
	}
	detail := preview.PendingDetail[0]
	if detail.StepID != "once" || detail.Status != StepUnknown {
		t.Fatalf("detail=%+v; want the unknown step", detail)
	}
	if detail.ExitCode == nil || *detail.ExitCode != 1 {
		t.Fatalf("detail exit code=%v; want the recorded 1", detail.ExitCode)
	}
	if len(detail.Outputs) != 1 || detail.Outputs[0].Path != outputPath || detail.Outputs[0].Digest == "" {
		t.Fatalf("detail outputs=%+v; want the recorded output observation", detail.Outputs)
	}
	if len(preview.Pending) != 1 || preview.Pending[0] != detail.StepID {
		t.Fatalf("pending names=%v do not match detail step %q", preview.Pending, detail.StepID)
	}
}

func TestPreviewResumeDetailCarriesTheAdmittedEKITask(t *testing.T) {
	server := newEKIStubServer(t, 202, `{"schema":"eki.task-accepted/v1","task_id":"tsk_lookup","status":"queued","submitted_at":"2026-01-01T00:00:00Z","replayed":false,"request_fingerprint":"fp"}`)
	defer server.Close()
	t.Setenv("EKI_CONTROL_TOKEN", "lookup-token")
	directory := t.TempDir()
	body := `{
  "schemaVersion": "tei.reference.job-workflow/v0",
  "id": "preview-eki-detail",
  "revision": "1",
  "runKey": {"source": "fixed", "value": "preview-eki-one"},
  "steps": [{"id":"delegate","kind":"eki","eki":{"executor":"dev.example.transform","cpuMillis":1000,"memoryBytes":268435456,"wallSeconds":300,"outputBytesMax":16777216,"networkBytesMax":134217728}}]
}`
	specPath := writeSpec(t, directory, "spec.json", body)
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
		EKIURL:      server.URL, EKITokenEnv: "EKI_CONTROL_TOKEN",
	}
	if _, err := Run(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || preview.OK {
		t.Fatalf("delegated preview did not refuse: report=%+v err=%v", preview, previewErr)
	}
	if len(preview.PendingDetail) != 1 || preview.PendingDetail[0].EKITaskID != "tsk_lookup" {
		t.Fatalf("pending detail=%+v; want the admitted task id", preview.PendingDetail)
	}
}

// TestPreviewResumeDetailSummarisesFanoutItems pins that a pending fan-out step
// tells the operator how many items succeeded, failed or never ran before the
// step is resolved.
func TestPreviewResumeDetailSummarisesFanoutItems(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	writeFanoutItems(t, itemsPath, []string{"p1", "bad-once", "p3"})
	// mark the middle item as fail-once without editing the helper: the item
	// record carries the fail marker by payload.
	items := []map[string]any{
		{"payload": "p1"},
		{"payload": "p2", "fail": "once"},
		{"payload": "p3"},
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemsPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 2, "")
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
		t.Fatalf("first verdict=%s; want an unknown item", first.Verdict)
	}
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || preview.OK {
		t.Fatalf("preview did not refuse: report=%+v err=%v", preview, previewErr)
	}
	if len(preview.PendingDetail) != 1 || preview.PendingDetail[0].FanoutItems == nil {
		t.Fatalf("pending detail has no fanout counts: %+v", preview.PendingDetail)
	}
	counts := preview.PendingDetail[0].FanoutItems
	if counts.Total != 3 || counts.Succeeded != 1 || counts.Unknown != 1 || counts.NotRun != 1 {
		t.Fatalf("fanout counts=%+v; want total 3, succeeded 1, unknown 1, not-run 1", counts)
	}
}
