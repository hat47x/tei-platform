package main

import (
	"strings"
	"testing"

	"tei/internal/runlog"
)

// singletonWorkspace is the calendar workspace with `concurrency singleton`
// declared, so the plan's one-at-a-time promise is visible to the command.
func singletonWorkspace(t *testing.T) string {
	t.Helper()
	return writeSingletonWorkspace(t)
}

func writeSingletonWorkspace(t *testing.T) string {
	t.Helper()
	root := runPlanCalendarWorkspace(t)
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", `namespace sales

data Order {
    attribute orderedon type std.date
}

capability sales.close {
    input order sales.order
    outcome closed sales.order
    effect update sales.order
}

run-plan monthly_close {
    operation sales.close
    key sales.order.orderedon
    concurrency singleton
    resume checkpoint
    output sales.order
    autonomy attended
}
`)
	return root
}

// seedRunRecord writes one run record through runlog.File, the same store the
// command reads, so the test does not invent a second format.
func seedRunRecord(t *testing.T, path, planID, key string, status runlog.Status) {
	t.Helper()
	journal := runlog.File{Path: path}
	if err := journal.Append(runlog.Record{
		RunKey:  runlog.RunKey(planID, []string{key}),
		PlanID:  planID,
		Key:     []string{key},
		Attempt: 1,
		Status:  status,
	}); err != nil {
		t.Fatal(err)
	}
}

// TestARunPlanAnswerNamesASingletonConflict fixes the user-visible answer: with
// one unfinished run of the plan already recorded, the preflight says the plan
// declares one run at a time, names the unfinished run, and is not runnable.
func TestARunPlanAnswerNamesASingletonConflict(t *testing.T) {
	root := singletonWorkspace(t)
	runLog := t.TempDir() + "/run.jsonl"
	seedRunRecord(t, runLog, "sales.monthly_close", "2026-09-15", runlog.Failed)

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "monthly_close",
		Inputs:     []string{"orderedon=2026-10-15"},
		RunLogPath: runLog,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	preflight := preflightOf(t, envelope)
	if preflight["runnable"] != false {
		t.Fatalf("a conflicting singleton run was reported runnable: %v", preflight["runnable"])
	}
	reason, _ := preflight["concurrencyReason"].(string)
	if !strings.Contains(reason, "singleton") {
		t.Fatalf("the reason does not name the declaration: %q", reason)
	}
	if !strings.Contains(reason, "2026-09-15") {
		t.Fatalf("the reason does not name the unfinished run: %q", reason)
	}
}

// TestAnExecutedRunRefusesASingletonConflict fixes the executed path: the same
// conflict refuses to start, and the refusal names it instead of beginning work.
func TestAnExecutedRunRefusesASingletonConflict(t *testing.T) {
	root := singletonWorkspace(t)
	runLog := t.TempDir() + "/run.jsonl"
	seedRunRecord(t, runLog, "sales.monthly_close", "2026-09-15", runlog.Running)

	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:   root,
		Plan:        "monthly_close",
		Inputs:      []string{"orderedon=2026-10-15"},
		RunLogPath:  runLog,
		Application: "app",
		Execute:     true,
	})
	if code == 0 {
		t.Fatalf("an executed run started despite a singleton conflict: %v", envelope)
	}
	errorBody, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("the refusal carries no error: %v", envelope)
	}
	message, _ := errorBody["message"].(string)
	if !strings.Contains(message, "singleton") || !strings.Contains(message, "2026-09-15") {
		t.Fatalf("the refusal does not name the declaration and the other run: %q", message)
	}
}

// TestTheAnswerSaysWhenTheDeclarationWasNotChecked fixes the third state: with
// no run log the answer cannot check the declaration and says so, without
// claiming the run is blocked by concurrency.
func TestTheAnswerSaysWhenTheDeclarationWasNotChecked(t *testing.T) {
	root := singletonWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: root,
		Plan:      "monthly_close",
		Inputs:    []string{"orderedon=2026-10-15"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	reason, _ := preflightOf(t, envelope)["concurrencyReason"].(string)
	if !strings.Contains(reason, "cannot be checked") {
		t.Fatalf("the answer does not say the declaration was not checked: %q", reason)
	}
}
