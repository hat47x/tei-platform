package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/execution"
	"tei/internal/workspace"
)

// runPlanResumeWorkspace declares a plan and writes a run record for it under a
// plan revision that is not the one the command will compute, so a resume must
// be refused. The run key is built literally from the plan ID and the key value.
func runPlanResumeWorkspace(t *testing.T, recordPlanRevision string) (root, logPath string) {
	t.Helper()
	root = runPlanWorkspace(t, "attended", "checkpoint")
	logPath = filepath.Join(t.TempDir(), "run.jsonl")
	record := `{"runKey":"sales.monthly_close\u001f2026-10","planId":"sales.monthly_close","key":["2026-10"],` +
		`"attempt":1,"fenceEpoch":1,"status":"running","steps":["sales.decide_close_date"],` +
		`"planRevision":"` + recordPlanRevision + `","sourceRevision":""}` + "\n"
	if err := os.WriteFile(logPath, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, logPath
}

// TestRunPlanRefusesAResumeUnderAChangedPlan is the caller-visible half of the
// recovery rule: a run recorded under a different plan declaration must not be
// resumed. Continuing would run the rest of a sequence the earlier step did not
// follow.
func TestRunPlanRefusesAResumeUnderAChangedPlan(t *testing.T) {
	root, logPath := runPlanResumeWorkspace(t, "a-plan-revision-that-is-not-this-one")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "monthly_close",
		Inputs:     []string{"month=2026-10"},
		RunLogPath: logPath,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	if preflight["action"] != "refuse" {
		t.Fatalf("action=%v; a changed plan must not resume", preflight["action"])
	}
	if preflight["runnable"] != false {
		t.Fatalf("runnable=%v", preflight["runnable"])
	}
	decision := preflight["decision"].(string)
	if !strings.Contains(decision, "plan changed") {
		t.Fatalf("decision=%q does not say the plan changed", decision)
	}
	// The recorded step is not reported as settled either: the refusal decided
	// nothing about the steps.
	for _, raw := range preflight["steps"].([]any) {
		step := raw.(map[string]any)
		if step["status"] != "not-reached" {
			t.Fatalf("%v is %v; a refused run reaches no step", step["operation"], step["status"])
		}
	}
}

// TestRunPlanResumesWhenThePlanIsUnchanged is the contrast: the same declaration
// resumes, so the check does not refuse every run.
func TestRunPlanResumesWhenThePlanIsUnchanged(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	logPath := filepath.Join(t.TempDir(), "run.jsonl")
	// First run the preflight against a start, then write the record it would
	// have written. The revision is read from the command's own answer so the
	// test compares the real value rather than a guess at its format.
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "monthly_close",
		Inputs:    []string{"month=2026-10"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	runKey, _ := preflight["runKey"].(string)
	if runKey == "" {
		t.Fatalf("the preflight named no run key: %v", preflight)
	}
	planRevision := runPlanRevisionOf(t, root, "monthly_close")
	record := `{"runKey":"` + strings.ReplaceAll(runKey, "\x1f", `\u001f`) + `","planId":"sales.monthly_close",` +
		`"key":["2026-10"],"attempt":1,"fenceEpoch":1,"status":"running",` +
		`"steps":["sales.decide_close_date"],"planRevision":"` + planRevision + `"}` + "\n"
	if err := os.WriteFile(logPath, []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}

	code, envelope = runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "monthly_close",
		Inputs:     []string{"month=2026-10"},
		RunLogPath: logPath,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight = preflightOf(t, envelope)
	if preflight["action"] != "resume" {
		t.Fatalf("action=%v; an unchanged plan must resume", preflight["action"])
	}
	if preflight["runnable"] != true {
		t.Fatalf("runnable=%v", preflight["runnable"])
	}
}

// runPlanRevisionOf computes the revision the command compares against, through
// the same helper the command uses.
func runPlanRevisionOf(t *testing.T, root, planName string) string {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := execution.FindRunPlan(loaded.World, planName)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := runPlanRevision(plan)
	if err != nil {
		t.Fatal(err)
	}
	return revision
}
