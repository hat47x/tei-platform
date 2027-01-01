package execution_test

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/operations"
	"tei/internal/runlog"
)

func TestMissingComposedCheckStopsRunAndPreflight(t *testing.T) {
	period := execution.PeriodPreconditions(periodSurface(), map[string]operations.PeriodState{"sales.month": operations.PeriodOpen})
	effects := execution.EffectPreconditions(lateEffectRules(), &countingObserver{})
	cases := []struct {
		name  string
		check execution.PreconditionFunc
	}{
		{"empty", execution.CombinePreconditions()},
		{"all-nil", execution.CombinePreconditions(nil, nil)},
		{"first", execution.CombinePreconditions(nil, period, effects)},
		{"middle", execution.CombinePreconditions(period, execution.RulePreconditions(nil), effects)},
		{"last", execution.CombinePreconditions(period, effects, nil)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.check != nil {
				t.Fatal("a missing observation must invalidate the composition")
			}
			plan := unattendedPlan()
			journal := &runJournal{}
			calls := 0
			step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
				calls++
				return execution.StepResult{Operation: string(operation), Status: "resolved"}
			}
			const want = "no precondition check is configured"
			preflight, err := execution.PreflightRun(execution.PreflightRequest{
				Plan: plan, KeyValues: []string{"2026-10"}, Journal: journal, Preconditions: tc.check,
			})
			if err != nil || preflight.Runnable || len(preflight.Steps) != 3 ||
				preflight.Steps[0].Status != execution.StepBlocked || preflight.Steps[0].Detail != want ||
				preflight.Steps[1].Status != execution.StepNotReached || len(journal.records) != 0 {
				t.Fatalf("preflight=%+v err=%v journal=%+v", preflight, err, journal.records)
			}
			_, results, err := execution.RunPlanBound(context.Background(), plan, []string{"2026-10"}, journal, step, tc.check, nil, runlog.Binding{})
			if err != nil || calls != 0 || len(results) != 1 || results[0].Status != "blocked" || results[0].Detail != want {
				t.Fatalf("results=%+v calls=%d err=%v", results, calls, err)
			}
			if len(journal.records) == 0 || journal.records[len(journal.records)-1].Status != runlog.Blocked {
				t.Fatalf("journal=%+v, want blocked", journal.records)
			}
			// The absence of a check does not stop an attended plan.
			attended := closePlan()
			_, results, err = execution.RunPlan(context.Background(), attended, []string{"2026-10"}, &runJournal{}, step, tc.check)
			if err != nil || calls != 3 || len(results) != 3 {
				t.Fatalf("attended results=%+v calls=%d err=%v", results, calls, err)
			}
		})
	}
}
