package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
)

// unresolvedJournal is a run whose first attempt ended with the effect of the
// first operation unknown. The run key literal is built here so the expectation
// does not come from the code under test.
func unresolvedJournal() *runJournal {
	return &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Failed,
		Unresolved: []string{"sales.order.fulfil_a"},
	}}}
}

// TestResolverSayingAppliedSettlesTheStep pins the first resolution: the lookup
// found the effect applied, so the step is recorded as finished and is not run
// again.
func TestResolverSayingAppliedSettlesTheStep(t *testing.T) {
	journal := unresolvedJournal()
	ran := 0
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		ran++
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return execution.ResolutionApplied, nil
	}
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 2 || results[0].Status != "resolved" {
		t.Fatalf("results=%+v; the applied step is settled, not run", results)
	}
	if ran != 1 {
		t.Fatalf("step ran %d time(s); only the second operation runs", ran)
	}
	last := journal.records[len(journal.records)-1]
	if len(last.Unresolved) != 0 {
		t.Fatalf("unresolved=%v; a resolved step leaves the list", last.Unresolved)
	}
	// Both operations are recorded as finished: the lookup settled the first
	// one, and the second one ran. The point of the assertion is that the
	// first is listed as finished rather than absent.
	if len(last.Steps) != 2 {
		t.Fatalf("steps=%v; the settled step and the run step are both finished", last.Steps)
	}
	if !contains(last.Steps, "sales.order.fulfil_a") {
		t.Fatalf("steps=%v; the applied step is recorded as finished", last.Steps)
	}
	if last.Status != runlog.Completed {
		t.Fatalf("status=%q; nothing is left to do", last.Status)
	}
}

// contains reports whether values holds want.
func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// TestResolverSayingNotAppliedLetsTheStepRun is the second resolution: the
// lookup proved the effect did not land, so the step runs normally.
func TestResolverSayingNotAppliedLetsTheStepRun(t *testing.T) {
	journal := unresolvedJournal()
	var ran []string
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		ran = append(ran, string(operation))
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return execution.ResolutionNotApplied, nil
	}
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(ran) != 2 {
		t.Fatalf("ran=%v; both operations run once the unknown is cleared", ran)
	}
	if results[0].Status != "resolved" {
		t.Fatalf("results[0]=%+v", results[0])
	}
	last := journal.records[len(journal.records)-1]
	if len(last.Unresolved) != 0 {
		t.Fatalf("unresolved=%v", last.Unresolved)
	}
	if last.Status != runlog.Completed {
		t.Fatalf("status=%q", last.Status)
	}
}

// TestResolverSayingUnknownKeepsTheRunBlocked is the case that must not become
// a permission: "we looked and could not tell" is not "it did not land".
func TestResolverSayingUnknownKeepsTheRunBlocked(t *testing.T) {
	journal := unresolvedJournal()
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return execution.ResolutionUnknown, nil
	}
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if called {
		t.Fatal("an unknown resolution let the step run")
	}
	if len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("results=%+v", results)
	}
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Blocked {
		t.Fatalf("status=%q", last.Status)
	}
	if len(last.Unresolved) != 1 {
		t.Fatalf("unresolved=%v; an unknown stays unresolved", last.Unresolved)
	}
}

// TestResolverReturningAGarbageWordDoesNotUnlockTheStep keeps a resolver's
// typo from being read as a decision.
func TestResolverReturningAGarbageWordDoesNotUnlockTheStep(t *testing.T) {
	journal := unresolvedJournal()
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return execution.Resolution("mayby"), nil
	}
	_, _, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err == nil {
		t.Fatal("an unchecked resolution word was accepted")
	}
	if !strings.Contains(err.Error(), "mayby") {
		t.Fatalf("the error does not name the word: %v", err)
	}
	if called {
		t.Fatal("a step ran after a resolver returned an unchecked word")
	}
}

// TestResolverFailureLeavesTheRunUnresolved keeps a failed lookup a stop, not a
// reason to proceed.
func TestResolverFailureLeavesTheRunUnresolved(t *testing.T) {
	journal := unresolvedJournal()
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		t.Fatalf("%s ran after the lookup failed", operation)
		return execution.StepResult{}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return execution.ResolutionUnknown, context.DeadlineExceeded
	}
	if _, _, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve); err == nil {
		t.Fatal("a failed lookup was read as a resolution")
	}
	// The record must still say the step is unresolved: nothing was learned.
	last := journal.records[len(journal.records)-1]
	if len(last.Unresolved) != 1 || last.Unresolved[0] != "sales.order.fulfil_a" {
		t.Fatalf("unresolved=%v", last.Unresolved)
	}
}

// TestRunPlanWithoutAResolverStillStops is the contrast that keeps the default
// safe: the older entry point has no lookup, so it stops exactly as before.
func TestRunPlanWithoutAResolverStillStops(t *testing.T) {
	journal := unresolvedJournal()
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		t.Fatalf("%s ran without a lookup", operation)
		return execution.StepResult{}
	}
	_, results, err := execution.RunPlan(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("results=%+v; the run must stop without a lookup", results)
	}
}
