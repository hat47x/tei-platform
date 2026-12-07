package main

// `run-plan -execute` runs a planned effect through the command boundary: it is
// the one part of `run-plan` that is not read-only. The command refuses to run
// at all unless the caller states where the run is recorded and which
// application the plan's capabilities belong to. Neither refusal was tested
// when the gate was added, so a change that dropped one would let a run happen
// without the record or the application the caller never named.
//
// The two tests below are the caller-visible half of that gate.

import (
	"path/filepath"
	"strings"
	"testing"
)

// "run-plan requires -workspace" is already the first refusal; these tests pass
// a workspace so the -execute gate itself is what answers.

// -execute without -run-log is refused: an executed run must record itself.
//
// The code is checked rather than only the "not ok" state, because the point is
// that the command stops at the argument boundary and says which argument is
// missing, not that it failed somewhere deeper after touching the plan.
func TestRunPlanExecuteRequiresARunLog(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:   root,
		Plan:        "monthly_close",
		Inputs:      []string{"month=2026-10"},
		Application: "sales",
		Execute:     true,
		// RunLogPath deliberately unset.
	})

	failure, _ := envelope["error"].(map[string]any)
	if failure == nil {
		t.Fatalf("-execute without -run-log was not refused (code=%d): %v", code, envelope)
	}
	if got, _ := failure["code"].(string); got == "" || got != "INVALID_ARGUMENT" {
		t.Fatalf("refusal code = %q, want INVALID_ARGUMENT", got)
	}
	message, _ := failure["message"].(string)
	if !strings.Contains(message, "execute") || !strings.Contains(message, "run-log") {
		t.Fatalf("the refusal does not name the missing argument: %q", message)
	}
}

// -execute without -application is refused: a plan names capabilities, and
// without the application the command cannot know whose capabilities to run.
func TestRunPlanExecuteRequiresAnApplication(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	logPath := filepath.Join(t.TempDir(), "run.jsonl")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "monthly_close",
		Inputs:     []string{"month=2026-10"},
		RunLogPath: logPath,
		Execute:    true,
		// Application deliberately unset.
	})

	failure, _ := envelope["error"].(map[string]any)
	if failure == nil {
		t.Fatalf("-execute without -application was not refused (code=%d): %v", code, envelope)
	}
	if got, _ := failure["code"].(string); got != "INVALID_ARGUMENT" {
		t.Fatalf("refusal code = %q, want INVALID_ARGUMENT", got)
	}
	message, _ := failure["message"].(string)
	if !strings.Contains(message, "execute") || !strings.Contains(message, "application") {
		t.Fatalf("the refusal does not name the missing argument: %q", message)
	}
}

// A read-only run needs neither: the command must stay usable without -run-log
// or -application, so the gate cannot be tightened past what -execute needs.
func TestRunPlanWithoutExecuteNeedsNeitherRunLogNorApplication(t *testing.T) {
	root := runPlanWorkspace(t, "attended", "checkpoint")
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "monthly_close",
		Inputs:    []string{"month=2026-10"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if failure, ok := envelope["error"].(map[string]any); ok && failure != nil {
		t.Fatalf("a read-only run was refused for a reason only -execute needs: %v", envelope)
	}
}
