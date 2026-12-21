package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunPlanReportsWhichStepsMayBeDelegated fixes the user-visible shape of
// the delegation material: the plan answer names, per step, the execution class
// and whether the work may be handed to an environment that answers only an
// admission.
func TestRunPlanReportsWhichStepsMayBeDelegated(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	steps := delegationOf(t, envelope)
	if len(steps) != 1 {
		t.Fatalf("delegation=%+v, want one step for the one-operation plan", steps)
	}
	if steps[0]["operation"] != "sales.close" {
		t.Fatalf("delegation[0].operation=%v", steps[0]["operation"])
	}
	// sales.close declares `effect update sales.order`, so its work may not be
	// delegated to an environment whose answer is only an admission.
	if steps[0]["class"] != "business-effect" || steps[0]["eligible"] != false {
		t.Fatalf("delegation[0]=%+v, want business-effect and not eligible", steps[0])
	}
	reason, _ := steps[0]["reason"].(string)
	if !strings.Contains(reason, "admission") {
		t.Fatalf("the reason does not name why an admission is not enough: %q", reason)
	}
}

// TestAPlanWithNoEffectsIsDelegationEligible fixes the other side: a plan whose
// single operation declares no effect is reported eligible, so the answer does
// not refuse every plan.
func TestAPlanWithNoEffectsIsDelegationEligible(t *testing.T) {
	root := runPlanCalendarWorkspace(t)
	// The same fixture, with the capability's declared effect removed: the
	// shape a side-effect-free step has.
	source, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "close.tei"))
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "semantic/sales/close.tei", strings.Replace(string(source),
		"    effect update sales.order\n", "", 1))
	code, envelope := runRunPlan(t, runPlanInputs{
		Workspace:    root,
		Plan:         "monthly_close",
		BusinessDate: "2026-10-15",
		TimeZone:     "Asia/Tokyo",
	})
	if code != 0 {
		t.Fatalf("code=%d envelope=%v", code, envelope)
	}
	steps := delegationOf(t, envelope)
	if len(steps) != 1 {
		t.Fatalf("delegation=%+v", steps)
	}
	if steps[0]["class"] != "pure-computation" || steps[0]["eligible"] != true {
		t.Fatalf("delegation[0]=%+v, want pure-computation and eligible", steps[0])
	}
}

// delegationOf reads the delegation list out of the preflight.
func delegationOf(t *testing.T, envelope map[string]any) []map[string]any {
	t.Helper()
	preflight := preflightOf(t, envelope)
	raw, ok := preflight["delegation"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		entry, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("delegation entry is not an object: %v", item)
		}
		out = append(out, entry)
	}
	return out
}
