package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
)

// A negative lookup answers only what happened earlier. It must not authorize
// work in a period that closed while the result was being investigated.
func TestNegativeLookupStillChecksThisAttempt(t *testing.T) {
	const first, second = "sales.order.fulfil_a", "sales.order.fulfil_b"
	for _, tc := range []struct {
		name   string
		refuse bool
		want   string
	}{
		{"closed", true, "the period refuses this operation"},
		{"no check", false, "no precondition check is configured"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := mustStageFixture(t, stageScenario{previousSteps: []string{first}, unresolvedNext: second, unattended: true, preconditionRefuses: tc.refuse})
			f.journal.records[0].UnresolvedAttempts = map[string]int{second: 1}
			lookups := 0
			resolve := func(_ context.Context, op core.CanonicalID) (execution.Resolution, error) {
				if op != second {
					t.Fatalf("unexpected lookup of %s", op)
				}
				lookups++
				return execution.ResolutionNotApplied, nil
			}
			p := mustPreflight(f, resolve)
			if p.Runnable || p.StopAt != second || len(p.Steps) != 3 || p.Steps[0].Status != execution.StepSettled ||
				p.Steps[1].Status != execution.StepBlocked || p.Steps[1].Detail != tc.want || p.Steps[2].Status != execution.StepNotReached {
				t.Errorf("preflight=%+v stop=%q", p.Steps, p.StopAt)
			}
			if lookups != 1 || len(f.journal.records) != 1 || f.journal.records[0].UnresolvedAttempts[second] != 1 {
				t.Fatal("preflight must only observe the original attempt")
			}
			_, steps, err := execution.RunPlanWithResolution(context.Background(), f.plan, f.keys, f.journal, countingStep(&f.runs), f.preconditions, resolve)
			last := f.journal.records[len(f.journal.records)-1]
			if err != nil || lookups != 2 || f.runs != 0 || len(steps) != 2 || steps[1].Status != "blocked" || steps[1].Detail != tc.want ||
				last.Status != runlog.Blocked || len(last.Unresolved) != 0 || len(last.UnresolvedAttempts) != 0 || len(last.Steps) != 1 || last.Steps[0] != first {
				t.Fatalf("steps=%+v runs=%d lookups=%d last=%+v err=%v", steps, f.runs, lookups, last, err)
			}
			// Only the current stop remains. A new call can proceed without another
			// lookup, and without repeating the step already finished.
			open := func(core.CanonicalID) string { return "" }
			_, steps, err = execution.RunPlanWithResolution(context.Background(), f.plan, f.keys, f.journal, countingStep(&f.runs), open, resolve)
			if err != nil || lookups != 2 || f.runs != 2 || len(steps) != 3 || steps[0].Status != "settled" || steps[1].Status != "resolved" || steps[2].Status != "resolved" {
				t.Fatalf("after opening: steps=%+v runs=%d lookups=%d err=%v", steps, f.runs, lookups, err)
			}
		})
	}
}

func TestNegativeLookupStillChecksDeclaredRequirements(t *testing.T) {
	const op = "sales.with_guard"
	plan := requirementPlan(op)
	keys := []string{"1"}
	j := &runJournal{records: []runlog.Record{{
		RunKey: runlog.RunKey(string(plan.ID), keys), PlanID: string(plan.ID), Key: keys, Attempt: 1, FenceEpoch: 1, Status: runlog.Failed,
		Unresolved: []string{op}, UnresolvedAttempts: map[string]int{op: 1},
	}}}
	resolve := answeringResolver(execution.ResolutionNotApplied)
	open := func(core.CanonicalID) string { return "" }
	world := requirementWorld()
	p, err := execution.PreflightRun(execution.PreflightRequest{Plan: plan, World: world, KeyValues: keys, Journal: j, Resolve: resolve, Preconditions: open})
	if err != nil || p.Runnable || p.StopAt != op || len(p.Steps) != 1 || p.Steps[0].Status != execution.StepBlocked || !strings.Contains(p.Steps[0].Detail, "detailGuard digest") {
		t.Errorf("preflight=%+v err=%v", p.Steps, err)
	}
	_, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{Plan: plan, World: world, KeyValues: keys, Journal: j, Resolve: resolve, Preconditions: open})
	if err != nil || len(steps) != 1 || steps[0].Status != "blocked" || !strings.Contains(steps[0].Detail, "detailGuard digest") {
		t.Fatalf("steps=%+v err=%v", steps, err)
	}
}
