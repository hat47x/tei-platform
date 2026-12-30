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
	"os"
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

// Read values that contradict each other are an argument error before the run
// is recorded, with or without -execute.
func TestRunPlanRefusesContradictoryReadValues(t *testing.T) {
	root := cliViewTransitionWorkspace(t, false)
	for _, execute := range []bool{false, true} {
		logPath := filepath.Join(t.TempDir(), "run.jsonl")
		_, envelope := runRunPlan(t, runPlanInputs{
			Workspace:       root,
			Plan:            "sales.order.set_status_batch",
			Inputs:          []string{"order_id=1001"},
			OperationInputs: []string{"order_id=1001", "status=approved", "expected:status=draft", "expected_null:sales.order.status="},
			RunLogPath:      logPath,
			Application:     "order_entry",
			Execute:         execute,
		})
		failure, _ := envelope["error"].(map[string]any)
		message, _ := failure["message"].(string)
		if failure["code"] != "INVALID_ARGUMENT" || !strings.Contains(message, "both a value and NULL") ||
			!strings.Contains(message, "expected:status, expected_null:sales.order.status") || strings.Contains(message, "draft") {
			t.Errorf("execute=%v: %v, want INVALID_ARGUMENT naming both inputs and no value", execute, envelope)
		}
		if _, err := os.Stat(logPath); !os.IsNotExist(err) {
			t.Errorf("execute=%v: the refused run left a record: %v", execute, err)
		}
	}
}

// A name given twice is refused, for the run key and for the operation inputs:
// one of the two values would otherwise be dropped without a word.
func TestRunPlanRefusesANameGivenTwice(t *testing.T) {
	root := cliViewTransitionWorkspace(t, false)
	base := runPlanInputs{Workspace: root, Plan: "sales.order.set_status_batch", Inputs: []string{"order_id=1001"}}
	key, operation := base, base
	key.Inputs = []string{"order_id=1001", "order_id=1002"}
	operation.OperationInputs = []string{"expected:status=draft", "expected:status=cancelled"}
	for want, inputs := range map[string]runPlanInputs{
		"-input order_id is given more than once":                  key,
		"-operation-input expected:status is given more than once": operation,
	} {
		_, envelope := runRunPlan(t, inputs)
		failure, _ := envelope["error"].(map[string]any)
		if failure["code"] != "INVALID_ARGUMENT" || failure["message"] != want {
			t.Errorf("%v, want INVALID_ARGUMENT %q", envelope, want)
		}
	}
}
