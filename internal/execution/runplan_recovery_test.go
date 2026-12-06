package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// recoveryPlan is a two-step plan whose steps are distinguishable in a result,
// so a test can tell which one the runner reached.
func recoveryPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "sales.fulfil",
		Operations: []core.CanonicalID{"sales.order.fulfil_a", "sales.order.fulfil_b"},
		Resume:     "checkpoint",
	}
}

// TestRunPlanRecordsAnUnknownEffectAsUnresolved pins the first half of the
// recovery rule: a step that ends without saying whether its effect landed is
// written to the run record as unresolved.
func TestRunPlanRecordsAnUnknownEffectAsUnresolved(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{
			Operation:     string(operation),
			Status:        "failed",
			Detail:        "the commit acknowledgement was lost",
			EffectUnknown: true,
		}
	}
	if _, _, err := execution.RunPlan(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Failed {
		t.Fatalf("status=%q, want failed", last.Status)
	}
	if len(last.Unresolved) != 1 || last.Unresolved[0] != "sales.order.fulfil_a" {
		t.Fatalf("unresolved=%v; the effect-unknown step must be recorded", last.Unresolved)
	}
	// A step that finished before the unknown one stays finished, so the next
	// attempt does not repeat it either.
	if len(last.Steps) != 0 {
		t.Fatalf("steps=%v; no step resolved in this attempt", last.Steps)
	}
}

// TestRunPlanDoesNotRecordARejectionAsUnresolved is the negative control: a
// business rejection has no effect to look up, so the step is retried next
// time. Recording it as unresolved would stall a run that can simply proceed.
func TestRunPlanDoesNotRecordARejectionAsUnresolved(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "rejected", Detail: "the order is not open"}
	}
	if _, _, err := execution.RunPlan(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	last := journal.records[len(journal.records)-1]
	if len(last.Unresolved) != 0 {
		t.Fatalf("unresolved=%v; a rejection has no unknown effect", last.Unresolved)
	}
}

// TestRunPlanStopsBeforeAnUnresolvedStepOnResume pins the second half: after a
// restart, the runner must not process the step again. It stops before it and
// names the step, instead of writing a second time on the chance that the first
// did not land.
func TestRunPlanStopsBeforeAnUnresolvedStepOnResume(t *testing.T) {
	journal := &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_a"},
	}}}
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	decision, results, err := execution.RunPlan(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("decision=%v; a failed run with checkpoints resumes", decision.Action)
	}
	if called {
		t.Fatal("a step with an unknown effect was processed again")
	}
	if len(results) != 1 || results[0].Operation != "sales.order.fulfil_a" || results[0].Status != "blocked" {
		t.Fatalf("results=%+v; the run must stop before the unresolved step", results)
	}
	if !strings.Contains(results[0].Detail, "look") {
		t.Fatalf("detail=%q does not say what to do", results[0].Detail)
	}
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Blocked {
		t.Fatalf("status=%q; stopping for a lookup is not a failure", last.Status)
	}
	// The unresolved step stays unresolved: this attempt learned nothing new
	// about it, so the next attempt must still stop.
	if len(last.Unresolved) != 1 || last.Unresolved[0] != "sales.order.fulfil_a" {
		t.Fatalf("unresolved=%v", last.Unresolved)
	}
}

// TestRunPlanDoesNotResolveAnUnknownByRerunningIt is the contrast that matters
// for a reader: the run stops even when the step would have answered
// "resolved". A passing step is not evidence that the earlier attempt did not
// land.
func TestRunPlanDoesNotResolveAnUnknownByRerunningIt(t *testing.T) {
	journal := &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_b"},
	}}}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	_, results, err := execution.RunPlan(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// The first step is not unresolved, so it runs; the second stops the run.
	if len(results) != 2 {
		t.Fatalf("results=%+v", results)
	}
	if results[0].Status != "resolved" {
		t.Fatalf("the first step is %q; it must run", results[0].Status)
	}
	if results[1].Status != "blocked" {
		t.Fatalf("the second step is %q; the unknown effect blocks it", results[1].Status)
	}
}

// TestPreflightShowsAnUnresolvedStepAsBlocked connects the preflight to the
// recovery rule: a person asking what the plan would do must see the lookup
// stop before running anything, not learn about it from a failure.
func TestPreflightShowsAnUnresolvedStepAsBlocked(t *testing.T) {
	journal := &preflightJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_a"},
	}}}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          recoveryPlan(),
		KeyValues:     []string{"1"},
		Journal:       journal,
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Runnable {
		t.Fatal("a run with an unresolved effect must not be runnable")
	}
	if preflight.StopAt != "sales.order.fulfil_a" {
		t.Fatalf("stopAt=%q", preflight.StopAt)
	}
	if preflight.Steps[0].Status != execution.StepBlocked {
		t.Fatalf("the unresolved step is %q, want blocked", preflight.Steps[0].Status)
	}
	if !strings.Contains(preflight.Steps[0].Detail, "look") {
		t.Fatalf("detail=%q", preflight.Steps[0].Detail)
	}
}
