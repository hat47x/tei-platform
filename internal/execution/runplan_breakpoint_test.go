package execution_test

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
)

// TestABreakpointStopsTheRunBeforeTheNamedOperation checks the design's D0
// "pause here" specification: the run stops before an operation a breakpoint
// names, the steps before it ran and are recorded, and the stopped step names
// the stop as the stop — so a reader of the record cannot confuse "the run was
// told to stop here" with "the operation refused".
func TestABreakpointStopsTheRunBeforeTheNamedOperation(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}

	decision, results, err := execution.RunPlanWithBreakpoints(
		context.Background(), closePlan(), []string{"2026-10"}, journal, step, nil, nil, runlog.Binding{},
		execution.Breakpoints{"sales.close"},
	)
	if err != nil {
		t.Fatalf("a breakpoint stop is recorded, not returned: %v", err)
	}
	// The steps before the breakpoint ran; the breakpoint step did not.
	if len(results) != 3 || results[2].Status != "blocked" {
		t.Fatalf("the run must stop before the named operation: %+v", results)
	}
	if results[2].Detail != "the run stops before this operation: a breakpoint names it" {
		t.Fatalf("the stopped step does not name the stop: %+v", results[2])
	}
	// The record keeps the steps that ran, and its status says the run
	// stopped rather than completed.
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Blocked || len(last.Steps) != 2 {
		t.Fatalf("the stopped run must record the steps that finished: %+v", last)
	}
	_ = decision
}

// TestARunWithoutBreakpointsRunsToEnd checks the zero value: a run without
// breakpoints runs to the end, which is the behaviour every existing caller
// already has.
func TestARunWithoutBreakpointsRunsToEnd(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}

	_, results, err := execution.RunPlanWithBreakpoints(
		context.Background(), closePlan(), []string{"2026-10"}, journal, step, nil, nil, runlog.Binding{},
		nil,
	)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("a run without breakpoints must reach the end: %+v", results)
	}
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Completed {
		t.Fatalf("the run must end completed: %+v", last)
	}
}

// TestARunResumesAfterABreakpointStop checks the resume: the same run key,
// run again without the breakpoint, continues after the steps the earlier
// attempt recorded — including the step the breakpoint stopped on.
func TestARunResumesAfterABreakpointStop(t *testing.T) {
	journal := &runJournal{}
	plan := closePlan()
	plan.Resume = "checkpoint"
	key := []string{"2026-10"}

	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}

	// First attempt: stop before sales.close.
	_, first, err := execution.RunPlanWithBreakpoints(
		context.Background(), plan, key, journal, step, nil, nil, runlog.Binding{},
		execution.Breakpoints{"sales.close"},
	)
	if err != nil {
		t.Fatalf("first attempt: %v", err)
	}
	if len(first) != 3 || first[2].Status != "blocked" {
		t.Fatalf("the first attempt must stop at the breakpoint: %+v", first)
	}

	// Second attempt: no breakpoints, so the run finishes.
	_, second, err := execution.RunPlanWithBreakpoints(
		context.Background(), plan, key, journal, step, nil, nil, runlog.Binding{},
		nil,
	)
	if err != nil {
		t.Fatalf("second attempt: %v", err)
	}
	for _, result := range second {
		// C3: a step finished in an earlier attempt is settled; a step this
		// attempt ran is resolved. Both mean the resumed run finished.
		if result.Status != "resolved" && result.Status != "settled" {
			t.Fatalf("the resumed run must finish: %+v", second)
		}
	}
	last := journal.records[len(journal.records)-1]
	if last.Status != runlog.Completed || len(last.Steps) != 3 {
		t.Fatalf("the resumed run must end completed with every step: %+v", last)
	}
}

// TestACallerPreconditionKeepsItsOwnReason checks the ordering: the caller's
// own stop hook answers first, so its reason is not relabelled as a
// breakpoint stop.
func TestACallerPreconditionKeepsItsOwnReason(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	own := func(operation core.CanonicalID) string {
		if operation == "sales.import" {
			return "the caller's own stop reason"
		}
		return ""
	}

	_, results, err := execution.RunPlanWithBreakpoints(
		context.Background(), closePlan(), []string{"2026-10"}, journal, step, own, nil, runlog.Binding{},
		execution.Breakpoints{"sales.close"},
	)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	// The attended run does not stop on the caller's unattended hook; it
	// annotates the step with the reason and keeps going. The breakpoint does
	// stop it. The caller's own reason is not relabelled as a breakpoint: the
	// annotated step keeps the caller's words.
	if len(results) != 3 || results[2].Status != "blocked" {
		t.Fatalf("the breakpoint must stop the run: %+v", results)
	}
	if results[1].Detail != "the caller's own stop reason" {
		t.Fatalf("the caller's reason must stay its own: %+v", results)
	}
	if results[2].Detail != "the run stops before this operation: a breakpoint names it" {
		t.Fatalf("the stopped step must name the breakpoint: %+v", results)
	}
}
