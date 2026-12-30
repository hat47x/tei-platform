package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestRepeatedRunPlanInputNameIsRefused fixes that a repeated name does not
// silently keep the last value, whether the values differ, agree or are missing.
// The Workspace path does not exist, so the refusal must come before anything is
// read. The same name in the two flags is no repetition.
func TestRepeatedRunPlanInputNameIsRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	refusal := func(inputs runPlanInputs) (int, any, string) {
		inputs.Workspace, inputs.Plan = missing, "p"
		code, envelope := runRunPlan(t, inputs)
		body, _ := envelope["error"].(map[string]any)
		message, _ := body["message"].(string)
		return code, body["code"], message
	}
	for _, pairs := range [][]string{{"order_id=O1", "order_id=O2"}, {"order_id=O1", "order_id=O1"}, {"order_id", "order_id"}} {
		for flagName, inputs := range map[string]runPlanInputs{
			"-input":           {Inputs: pairs},
			"-operation-input": {OperationInputs: pairs},
		} {
			code, kind, message := refusal(inputs)
			if code != 2 || kind != "INVALID_ARGUMENT" || !strings.Contains(message, flagName+` gives "order_id"`) {
				t.Errorf("%s %q: code=%d %v %q", flagName, pairs, code, kind, message)
			}
		}
	}
	if _, kind, message := refusal(runPlanInputs{Inputs: []string{"order_id=O1"}, OperationInputs: []string{"order_id=O1"}}); kind != "WORKSPACE_LOAD_FAILED" {
		t.Errorf("one name in each flag: %v %q, want the missing Workspace to be reported", kind, message)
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
