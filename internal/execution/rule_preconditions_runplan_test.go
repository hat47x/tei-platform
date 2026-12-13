package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
)

// TestUnattendedRunStopsOnASourceLessRuleCheck fixes C1's run-plan half: an
// unattended run that was given a rule check but no decision source must stop
// on the FIRST step and call no step function, whether the check is passed
// alone or composed with the open period and effect checks. Composing an
// "every check holds" style function must not turn the gap into a pass.
func TestUnattendedRunStopsOnASourceLessRuleCheck(t *testing.T) {
	cases := []struct {
		name  string
		check execution.PreconditionFunc
	}{
		{"alone", execution.RulePreconditions(nil)},
		{"composed-first", execution.CombinePreconditions(
			execution.RulePreconditions(nil),
			func(core.CanonicalID) string { return "" },
			func(core.CanonicalID) string { return "" },
		)},
	}
	for _, testCase := range cases {
		journal := &runJournal{}
		calls := 0
		step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
			calls++
			return execution.StepResult{Operation: string(operation), Status: "resolved"}
		}
		_, results, err := execution.RunPlan(context.Background(), unattendedPlan(), []string{"2026-10"}, journal, step, testCase.check)
		if err != nil {
			t.Fatalf("%s: a blocked run is not an error: %v", testCase.name, err)
		}
		if calls != 0 {
			t.Fatalf("%s: the step ran %d time(s); an unattended run without a rule source must not act", testCase.name, calls)
		}
		if len(results) != 1 || results[0].Status != "blocked" {
			t.Fatalf("%s: results=%+v, want exactly one blocked first step", testCase.name, results)
		}
		if !strings.Contains(results[0].Detail, "decision source") {
			t.Fatalf("%s: detail=%q, want it to name the missing rule decision source", testCase.name, results[0].Detail)
		}
		if last := journal.records[len(journal.records)-1]; last.Status != "blocked" {
			t.Fatalf("%s: journal status=%q, want blocked", testCase.name, last.Status)
		}
	}
}

// An attended run keeps its behaviour: a person is present, so the step runs
// and the unmet reason is recorded in the result's detail. The source-less
// check is a stated gap, not a refusal of the business condition.
func TestAttendedRunRunsAndRecordsASourceLessRuleCheck(t *testing.T) {
	journal := &runJournal{}
	calls := 0
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		calls++
		return execution.StepResult{Operation: string(operation), Status: "resolved", Detail: "ran with a person present"}
	}
	results, err := runAttended(t, journal, step, execution.RulePreconditions(nil))
	if err != nil {
		t.Fatalf("attended run: %v", err)
	}
	if calls != 3 || len(results) != 3 {
		t.Fatalf("calls=%d results=%+v, want the three steps of closePlan", calls, results)
	}
	if !strings.Contains(results[0].Detail, "decision source") {
		t.Fatalf("detail=%q, want the unmet check's reason recorded beside the run", results[0].Detail)
	}
}

func runAttended(t *testing.T, journal *runJournal, step execution.StepFunc, check execution.PreconditionFunc) ([]execution.StepResult, error) {
	t.Helper()
	_, results, err := execution.RunPlan(context.Background(), closePlan(), []string{"2026-10"}, journal, step, check)
	return results, err
}
