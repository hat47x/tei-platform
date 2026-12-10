package etlbatchslice_test

import (
	"strings"
	"testing"

	"tei/internal/runlog"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// The lookup refines only the unresolved-steps refusal, and only when every
// unresolved step has an answer. Everything the decision refused for other
// reasons stays refused, and a caller that supplies no lookups gets its
// decision unchanged.

func refusedDecision() (etlbatchslice.ResumeDecision, etlbatchslice.ResumeRequest) {
	req := etlbatchslice.ResumeRequest{
		Class:              etlbatchslice.ClassIdempotentWrite,
		RunKey:             "run-1",
		Found:              true,
		RecordedRunKey:     "run-1",
		RecordedStatus:     runlog.Failed,
		RecordedUnresolved: []string{"step-b", "step-a"},
	}
	decision := etlbatchslice.DecideResume(req)
	return decision, req
}

func TestLookupUnresolvedStepsRefusesUntilEveryStepHasAnAnswer(t *testing.T) {
	decision, req := refusedDecision()
	if decision.Action != runlog.Refuse {
		t.Fatalf("the unresolved gate did not refuse: %#v", decision)
	}
	// One of two steps answered: the refusal stands and names the gap.
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, []etlbatchslice.StepLookup{
		{Step: "step-a", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-1"},
	})
	if refined.Action != runlog.Refuse {
		t.Fatalf("a partial lookup lifted the refusal: %#v", refined)
	}
	if !strings.Contains(refined.Reason, "step-b") {
		t.Fatalf("reason does not name the unanswered step: %q", refined.Reason)
	}
}

func TestLookupUnresolvedStepsLiftsTheRefusalWhenAllApplied(t *testing.T) {
	decision, req := refusedDecision()
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, []etlbatchslice.StepLookup{
		{Step: "step-a", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-a"},
		{Step: "step-b", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-b"},
	})
	if refined.Action != runlog.Resume {
		t.Fatalf("all-applied did not lift the refusal: %#v", refined)
	}
	if !strings.Contains(refined.Reason, "accounted for") || !strings.Contains(refined.Reason, "op-a") {
		t.Fatalf("reason does not name the receipts: %q", refined.Reason)
	}
	if refined.LookupRequired {
		t.Fatal("a fully answered lookup still asks for another lookup")
	}
}

func TestLookupUnresolvedStepsLiftsTheRefusalWhenNotAppliedIsReprocessing(t *testing.T) {
	decision, req := refusedDecision()
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, []etlbatchslice.StepLookup{
		{Step: "step-a", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-a"},
		{Step: "step-b", Status: etlbatchslice.LookupNotApplied},
	})
	if refined.Action != runlog.Resume {
		t.Fatalf("a not-applied answer did not lift the refusal: %#v", refined)
	}
	if !strings.Contains(refined.Reason, "not applied") {
		t.Fatalf("reason does not name the reprocessed steps: %q", refined.Reason)
	}
}

func TestLookupUnresolvedStepsKeepsAConflictRefused(t *testing.T) {
	decision, req := refusedDecision()
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, []etlbatchslice.StepLookup{
		{Step: "step-a", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-a"},
		{Step: "step-b", Status: etlbatchslice.LookupConflict},
	})
	if refined.Action != runlog.Refuse {
		t.Fatalf("a conflict lifted the refusal: %#v", refined)
	}
	if !strings.Contains(refined.Reason, "conflict") {
		t.Fatalf("reason does not name the conflict: %q", refined.Reason)
	}
}

func TestLookupUnresolvedStepsLeavesOtherRefusalsAlone(t *testing.T) {
	// A completed run is refused for its own reason; a receipt cannot unsay it.
	req := etlbatchslice.ResumeRequest{
		Class:          etlbatchslice.ClassIdempotentWrite,
		RunKey:         "run-1",
		Found:          true,
		RecordedRunKey: "run-1",
		RecordedStatus: runlog.Completed,
	}
	decision := etlbatchslice.DecideResume(req)
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, []etlbatchslice.StepLookup{
		{Step: "whatever", Status: etlbatchslice.LookupApplied, ReceiptOperationID: "op-1"},
	})
	if refined.Action != runlog.Refuse {
		t.Fatalf("a completed-run refusal was lifted by a receipt: %#v", refined)
	}
	if !strings.Contains(refined.Reason, "already completed") {
		t.Fatalf("reason changed: %q", refined.Reason)
	}
}

func TestLookupUnresolvedStepsWithNoLookupsIsTheDecisionBrought(t *testing.T) {
	decision, req := refusedDecision()
	refined := etlbatchslice.LookupUnresolvedSteps(decision, req, nil)
	if refined.Action != runlog.Refuse || refined.Reason != decision.Reason {
		t.Fatalf("an empty lookup set changed the decision: %#v", refined)
	}
}
