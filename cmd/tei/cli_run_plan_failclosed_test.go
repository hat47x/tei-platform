package main

import (
	"strings"
	"testing"
)

// TestStoreFlagsWithoutExecuteAreRefused fixes that a store address given to a
// preflight is not accepted and then unused: -store-dsn names where an execution
// writes, so without -execute the flag would be silently dropped.
func TestStoreFlagsWithoutExecuteAreRefused(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
		StoreDSN:     "postgres://local/db",
		StoreConfirm: "db",
	})
	if code == 0 {
		t.Fatalf("a preflight accepted a store address it does not use: %v", envelope)
	}
	result, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("the refusal carries no error: %v", envelope)
	}
	if result["code"] != "INVALID_ARGUMENT" {
		t.Fatalf("error code=%v", result["code"])
	}
	message, _ := result["message"].(string)
	if !strings.Contains(message, "-execute") {
		t.Fatalf("the refusal does not name what is missing: %q", message)
	}
}

// TestOperationInputNoStepDeclaresIsRefused fixes the other silent drop: a
// value the boundary would never read is refused, and the message names both
// the unknown name and the declared ones.
func TestOperationInputNoStepDeclaresIsRefused(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:       root,
		Plan:            "monthly_close",
		BusinessDate:    "2026-10-15",
		TimeZone:        "Asia/Tokyo",
		OperationInputs: []string{"nonsense=value"},
	})
	if code == 0 {
		t.Fatalf("a preflight accepted an input no capability declares: %v", envelope)
	}
	errorBody, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("the refusal carries no error: %v", envelope)
	}
	message, _ := errorBody["message"].(string)
	if !strings.Contains(message, "nonsense") {
		t.Fatalf("the refusal does not name the undeclared input: %q", message)
	}
	if !strings.Contains(message, "declared:") {
		t.Fatalf("the refusal does not name what may be supplied: %q", message)
	}
}

// TestADeclaredOperationInputStillReachesTheAnswer fixes that the refusal is
// narrow: an input the plan's capability declares is accepted, so the guard
// does not turn a working call into an error.
func TestADeclaredOperationInputStillReachesTheAnswer(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:       root,
		Plan:            "monthly_close",
		BusinessDate:    "2026-10-15",
		TimeZone:        "Asia/Tokyo",
		OperationInputs: []string{"order=2026-10-15"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
}
