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

// boundPlan is a checkpointed two-step plan, so a resume is possible at all.
func boundPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "sales.fulfil",
		Operations: []core.CanonicalID{"sales.order.fulfil_a", "sales.order.fulfil_b"},
		Resume:     "checkpoint",
	}
}

// boundJournal is an earlier attempt that finished the first step and recorded
// the declaration it ran under. The revision values are written here so the
// expectation does not come from the code that produces them.
func boundJournal() *runJournal {
	return &runJournal{records: []runlog.Record{{
		RunKey:         runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:         "sales.fulfil",
		Key:            []string{"1"},
		Attempt:        1,
		FenceEpoch:     1,
		Status:         runlog.Running,
		Steps:          []string{"sales.order.fulfil_a"},
		PlanRevision:   "plan-v1",
		SourceRevision: "source-v1",
	}}}
}

func boundStep(t *testing.T) execution.StepFunc {
	return func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
}

// TestResumeUnderTheSameRevisionsProceeds is the positive case: nothing changed,
// so the checkpoint resumes and continues after the recorded step.
func TestResumeUnderTheSameRevisionsProceeds(t *testing.T) {
	journal := boundJournal()
	decision, results, err := execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		journal, boundStep(t), nil, nil,
		runlog.Binding{PlanRevision: "plan-v1", SourceRevision: "source-v1"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q; the same declaration must resume", decision.Action)
	}
	if len(results) != 2 || results[0].Status != "resolved" {
		t.Fatalf("results=%+v", results)
	}
	last := journal.records[len(journal.records)-1]
	if last.PlanRevision != "plan-v1" || last.SourceRevision != "source-v1" {
		t.Fatalf("the attempt did not record the declaration it ran under: %+v", last)
	}
}

// TestResumeUnderAChangedPlanIsRefused is the failure-recovery rule: an operation
// added, removed or reordered between attempts makes "continue after step N"
// describe a different sequence. Resuming would run the rest of a declaration
// the earlier steps did not follow.
func TestResumeUnderAChangedPlanIsRefused(t *testing.T) {
	journal := boundJournal()
	called := false
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	decision, results, err := execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		journal, step, nil, nil,
		runlog.Binding{PlanRevision: "plan-v2", SourceRevision: "source-v1"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%q; a changed plan must not resume", decision.Action)
	}
	if called || len(results) != 0 {
		t.Fatalf("a refused resume ran steps: called=%v results=%+v", called, results)
	}
	if !strings.Contains(decision.Reason, "plan changed") {
		t.Fatalf("reason=%q does not say the plan changed", decision.Reason)
	}
}

// TestResumeUnderAChangedSourceIsRefused is the other half: if the meaning
// changed, resuming would apply the remaining rules to work the earlier attempt
// did not judge the same way.
func TestResumeUnderAChangedSourceIsRefused(t *testing.T) {
	journal := boundJournal()
	decision, _, err := execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		journal, boundStep(t), nil, nil,
		runlog.Binding{PlanRevision: "plan-v1", SourceRevision: "source-v2"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Refuse {
		t.Fatalf("action=%q; a changed source must not resume", decision.Action)
	}
	if !strings.Contains(decision.Reason, "source changed") {
		t.Fatalf("reason=%q does not say the source changed", decision.Reason)
	}
}

// TestResumeWithoutARevisionClaimKeepsTheOlderBehaviour is the compatibility
// case. A caller that tracks no revisions, or a record written before the
// revision fields existed, must still resume: the check is a claim against a
// claim, not a requirement that every caller start tracking one.
func TestResumeWithoutARevisionClaimKeepsTheOlderBehaviour(t *testing.T) {
	journal := boundJournal()
	decision, _, err := execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		journal, boundStep(t), nil, nil, runlog.Binding{})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q; a caller that claims no revision keeps the older behaviour", decision.Action)
	}
	// And the other direction: a record that names no revision.
	old := &runJournal{records: []runlog.Record{{
		RunKey:     runlog.RunKey("sales.fulfil", []string{"1"}),
		PlanID:     "sales.fulfil",
		Key:        []string{"1"},
		Attempt:    1,
		FenceEpoch: 1,
		Status:     runlog.Running,
		Steps:      []string{"sales.order.fulfil_a"},
	}}}
	decision, _, err = execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		old, boundStep(t), nil, nil, runlog.Binding{PlanRevision: "plan-v1", SourceRevision: "source-v1"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if decision.Action != runlog.Resume {
		t.Fatalf("action=%q; a record with no revision cannot be contradicted", decision.Action)
	}
}

// TestPreflightRefusesAChangedPlanBeforeRunning is the point of the change: a
// person asking what the plan would do must see the refusal before anything
// runs, not discover it from a failed resume.
func TestPreflightRefusesAChangedPlanBeforeRunning(t *testing.T) {
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      boundPlan(),
		KeyValues: []string{"1"},
		Journal:   boundJournal(),
		Binding:   runlog.Binding{PlanRevision: "plan-v2", SourceRevision: "source-v1"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.Action != "refuse" || preflight.Runnable {
		t.Fatalf("action=%q runnable=%t; a changed plan must be refused", preflight.Action, preflight.Runnable)
	}
	for _, step := range preflight.Steps {
		if step.Status != execution.StepNotReached {
			t.Fatalf("%s is %q; a refused run reaches no step", step.Operation, step.Status)
		}
	}
}

// TestStartUnderARevisionRecordsIt lets the next attempt make the comparison:
// the first attempt has no earlier record, so it starts, and it must still write
// the declaration it ran under.
func TestStartUnderARevisionRecordsIt(t *testing.T) {
	journal := &runJournal{}
	_, _, err := execution.RunPlanBound(context.Background(), boundPlan(), []string{"1"},
		journal, boundStep(t), nil, nil,
		runlog.Binding{PlanRevision: "plan-v1", SourceRevision: "source-v1"})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	first := journal.records[0]
	if first.PlanRevision != "plan-v1" || first.SourceRevision != "source-v1" {
		t.Fatalf("the first attempt did not record the declaration: %+v", first)
	}
}
