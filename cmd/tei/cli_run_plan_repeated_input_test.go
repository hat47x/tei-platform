package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestRepeatedRunPlanInputNameIsRefused fixes that a repeated name does not
// silently keep the last value. The Workspace path does not exist, so the
// refusal must come before anything is read.
func TestRepeatedRunPlanInputNameIsRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	pairs := []string{"order_id=O1", "order_id=O2"}
	for flagName, inputs := range map[string]runPlanInputs{
		"-input":           {Workspace: missing, Plan: "p", Inputs: pairs},
		"-operation-input": {Workspace: missing, Plan: "p", OperationInputs: pairs},
	} {
		code, envelope := runRunPlan(t, inputs)
		body, _ := envelope["error"].(map[string]any)
		message, _ := body["message"].(string)
		if code != 2 || body["code"] != "INVALID_ARGUMENT" || !strings.Contains(message, flagName+` gives "order_id"`) {
			t.Errorf("%s: code=%d envelope=%v", flagName, code, envelope)
		}
	}
}

// TestOneRunPlanInputStillIdentifiesTheRun fixes that a name given once is
// accepted as before.
func TestOneRunPlanInputStillIdentifiesTheRun(t *testing.T) {
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace: "../../examples/etl-first-slice/workspace",
		Plan:      "etl.first_slice.batch",
		Inputs:    []string{"etl.order_row.order_id=O1"},
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
}
