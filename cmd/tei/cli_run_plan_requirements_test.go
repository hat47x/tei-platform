package main

import (
	"strings"
	"testing"
)

// requirementWorkspace declares one capability per declared requirement, and
// two plans differing only in autonomy, so the command's answer can be
// compared plan by plan.
func requirementWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: plan_requirements\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", `namespace sales

data Order {
    attribute orderedon type std.date
}

capability sales.close_guarded {
    input order sales.order
    outcome closed sales.order
    effect update sales.order
    detailGuard digest
}

capability sales.close_receipted {
    input order sales.order
    outcome closed sales.order
    effect update sales.order
    receipt required
}

run-plan guarded_unattended {
    operation sales.close_guarded
    key sales.order.orderedon
    resume checkpoint
    output sales.order
    autonomy unattended
}

run-plan guarded_attended {
    operation sales.close_guarded
    key sales.order.orderedon
    resume checkpoint
    output sales.order
    autonomy attended
}

run-plan receipted_attended {
    operation sales.close_receipted
    key sales.order.orderedon
    resume checkpoint
    output sales.order
    autonomy attended
}
`)
	return root
}

// requirementOf reads the declaredRequirements list of the preflight.
func requirementOf(t *testing.T, envelope map[string]any) []map[string]any {
	t.Helper()
	preflight := preflightOf(t, envelope)
	raw, ok := preflight["declaredRequirements"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		entry, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("declaredRequirements entry is not an object: %v", item)
		}
		out = append(out, entry)
	}
	return out
}

// TestRunPlanNamesTheDeclaredRequirementItCannotSatisfy fixes the user-visible
// contract: the answer names the detailGuard declaration and the reason, so a
// person reading the preflight sees what refuses the run before running it.
func TestRunPlanNamesTheDeclaredRequirementItCannotSatisfy(t *testing.T) {
	root := requirementWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{Workspace: root, Plan: "guarded_unattended", Inputs: []string{"orderedon=2026-10-15"}})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	items := requirementOf(t, envelope)
	if len(items) != 1 {
		t.Fatalf("declaredRequirements=%+v, want exactly the guarded operation", items)
	}
	if items[0]["requirement"] != "detailGuard" || items[0]["supplied"] != false {
		t.Fatalf("declaredRequirements[0]=%+v", items[0])
	}
	reason, _ := items[0]["reason"].(string)
	if !strings.Contains(reason, "detailGuard digest") {
		t.Fatalf("the reason does not name the declaration: %q", reason)
	}
	preflight := preflightOf(t, envelope)
	if preflight["runnable"] != false || preflight["stopAt"] != "sales.close_guarded" {
		t.Fatalf("an unattended plan with an unsatisfied declaration was not stopped: runnable=%v stopAt=%v",
			preflight["runnable"], preflight["stopAt"])
	}
}

// TestAnAttendedRunPlanReportsButStaysRunnable fixes the responsibility split:
// attendance is told about the declaration and is not refused, because the
// lookup a missing receipt would force is what the attending person does.
func TestAnAttendedRunPlanReportsButStaysRunnable(t *testing.T) {
	root := requirementWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{Workspace: root, Plan: "guarded_attended", Inputs: []string{"orderedon=2026-10-15"}})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	if items := requirementOf(t, envelope); len(items) != 1 {
		t.Fatalf("an attended plan must still report the declaration: %+v", items)
	}
	preflight := preflightOf(t, envelope)
	if preflight["runnable"] != true || preflight["stopAt"] != nil {
		t.Fatalf("an attended plan was stopped: runnable=%v stopAt=%v", preflight["runnable"], preflight["stopAt"])
	}
}

// TestAReceiptIsSuppliedByTheRunLog fixes the statement the command makes:
// with -run-log the journal is the operation identity and confirmed-result
// record, so a receipt requirement is satisfied and no declaration is
// reported; without it, nothing supplies the receipt and the run is refused.
func TestAReceiptIsSuppliedByTheRunLog(t *testing.T) {
	root := requirementWorkspace(t)

	code, withLog := runRunPlan(t, runPlanInputs{
		Workspace:  root,
		Plan:       "receipted_attended",
		Inputs:     []string{"orderedon=2026-10-15"},
		RunLogPath: t.TempDir() + "/run.jsonl",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, withLog)
	}
	if items := requirementOf(t, withLog); len(items) != 0 {
		t.Fatalf("a run log supplied the receipt, but the declaration was still reported: %+v", items)
	}
	if preflightOf(t, withLog)["runnable"] != true {
		t.Fatalf("the receipted plan was not runnable with a run log: %v", preflightOf(t, withLog))
	}

	code, withoutLog := runRunPlan(t, runPlanInputs{Workspace: root, Plan: "receipted_attended", Inputs: []string{"orderedon=2026-10-15"}})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, withoutLog)
	}
	items := requirementOf(t, withoutLog)
	if len(items) != 1 || items[0]["requirement"] != "receipt" {
		t.Fatalf("without a run log the receipt declaration must be reported: %+v", items)
	}
}

// TestAnExecutedRunBlocksAStepWhoseRequirementItCannotSatisfy fixes the
// executed path: a run that is asked to execute still stops before the step when
// the configured environment cannot supply a declared requirement, and the
// blocked step names the declaration. Nothing runs, so nothing is silently
// reported as done.
func TestAnExecutedRunBlocksAStepWhoseRequirementItCannotSatisfy(t *testing.T) {
	root := requirementWorkspace(t)
	runLog := t.TempDir() + "/run.jsonl"
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:   root,
		Plan:        "guarded_unattended",
		Inputs:      []string{"orderedon=2026-10-15"},
		RunLogPath:  runLog,
		Application: "app",
		Execute:     true,
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	run, ok := envelope["result"].(map[string]any)["run"].(map[string]any)
	if !ok {
		t.Fatalf("the answer carries no run: %v", envelope)
	}
	steps, ok := run["steps"].([]any)
	if !ok || len(steps) != 1 {
		t.Fatalf("run.steps=%v, want one step", run["steps"])
	}
	step, ok := steps[0].(map[string]any)
	if !ok {
		t.Fatalf("run.steps[0]=%v", steps[0])
	}
	if step["status"] != "blocked" {
		t.Fatalf("status=%v, want blocked", step["status"])
	}
	detail, _ := step["detail"].(string)
	if !strings.Contains(detail, "detailGuard digest") {
		t.Fatalf("the blocked step does not name the declaration: %q", detail)
	}
	// The run's own decision was to start, and it then stopped before the
	// step: those are two facts and the answer keeps both.
	decision, ok := run["decision"].(map[string]any)
	if !ok || decision["action"] != "start" {
		t.Fatalf("run.decision=%v, want a start decision that the step then stopped", run["decision"])
	}
}
