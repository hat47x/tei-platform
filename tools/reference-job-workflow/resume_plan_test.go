package jobflow

import (
	"context"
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
