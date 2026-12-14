package execution_test

import (
	"context"
	"fmt"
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
	if len(results) != 2 || results[0].Status != "settled" {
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
		return "", fmt.Errorf("the lookup cannot decide")
	}
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("a resolver error is a block, not a run failure: %v", err)
	}
	if called {
		t.Fatal("a resolver without an answer let the step run")
	}
	last := results[len(results)-1]
	if last.Status != "blocked" {
		t.Fatalf("last result=%+v, want blocked", last)
	}
	if !strings.Contains(last.Detail, "the lookup cannot decide") {
		t.Fatalf("the detail does not carry the resolver's words: %q", last.Detail)
	}
	lastRecord := journal.records[len(journal.records)-1]
	if len(lastRecord.Unresolved) != 1 {
		t.Fatalf("unresolved=%v; nothing was learned", lastRecord.Unresolved)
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
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("an unchecked word is a block, not a run failure: %v", err)
	}
	if called {
		t.Fatal("a step ran after a resolver returned an unchecked word")
	}
	last := results[len(results)-1]
	if last.Status != "blocked" {
		t.Fatalf("last result=%+v, want blocked", last)
	}
	if !strings.Contains(last.Detail, "mayby") {
		t.Fatalf("the detail does not name the word: %q", last.Detail)
	}
	lastRecord := journal.records[len(journal.records)-1]
	if len(lastRecord.Unresolved) != 1 {
		t.Fatalf("unresolved=%v; nothing was learned", lastRecord.Unresolved)
	}
}

// TestResolverFailureBlocksTheRunWithItsOwnWords keeps a failed lookup a stop,
// not a reason to proceed. Under C4 the run records the step blocked and the
// resolver's own words go into the detail: a caller reading the record sees
// why it stopped.
func TestResolverFailureBlocksTheRunWithItsOwnWords(t *testing.T) {
	journal := unresolvedJournal()
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		t.Fatalf("%s ran after the lookup failed", operation)
		return execution.StepResult{}
	}
	resolve := func(_ context.Context, _ core.CanonicalID) (execution.Resolution, error) {
		return "", context.DeadlineExceeded
	}
	_, results, err := execution.RunPlanWithResolution(context.Background(), recoveryPlan(), []string{"1"}, journal, step, nil, resolve)
	if err != nil {
		t.Fatalf("a resolver error is a block, not a run failure: %v", err)
	}
	last := results[len(results)-1]
	if last.Status != "blocked" {
		t.Fatalf("last result=%+v, want blocked", last)
	}
	if !strings.Contains(last.Detail, "context deadline exceeded") {
		t.Fatalf("the detail does not carry the resolver's words: %q", last.Detail)
	}
	// The record must still say the step is unresolved: nothing was learned.
	lastRecord := journal.records[len(journal.records)-1]
	if len(lastRecord.Unresolved) != 1 || lastRecord.Unresolved[0] != "sales.order.fulfil_a" {
		t.Fatalf("unresolved=%v", lastRecord.Unresolved)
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
