package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/security/orgaccess"
	"tei/internal/semantic"
)

// The organization approval operation is a plan step like any other. This proves
// the adapter's answer reaches the runner's unattended gate and changes what the
// plan does, rather than only answering a question nobody asks.
//
// A blocked step is not a completed one: the journal records the refusal, and no
// approval effect is claimed by the record.
func TestOrgAccessPreconditionsGateAnUnattendedRunPlan(t *testing.T) {
	operation := core.MustCanonicalID("org.approval.decide")
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{operation},
		Autonomy:   "unattended",
	}
	run := func(t *testing.T, decisions execution.OrgAccessDecisions) (bool, []execution.StepResult, runlog.Status) {
		t.Helper()
		journal := &orgCaseJournal{}
		called := false
		step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
			called = true
			return execution.StepResult{Operation: string(op), Status: "resolved"}
		}
		guards := execution.CombinePreconditions(execution.OrgAccessPreconditions(decisions))
		_, results, err := execution.RunPlan(context.Background(), plan, []string{"CASE-A1"}, journal, step, guards)
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return called, results, journal.lastStatus(t)
	}

	t.Run("eligible lets the step run and records completion", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision {
			return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
		})
		if !called || len(results) != 1 || results[0].Status != "resolved" || status != runlog.Completed {
			t.Fatalf("an eligible decision must let the unattended step run: called=%v results=%+v status=%s", called, results, status)
		}
	})

	t.Run("self-approval denial blocks before the operation runs", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision {
			return orgaccess.Decision{Outcome: orgaccess.DecisionIneligible, Reason: orgaccess.ReasonSelfApproval}
		})
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("a self-approval denial must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
		if !strings.Contains(results[0].Detail, orgaccess.ReasonSelfApproval) {
			t.Fatalf("detail=%q, want the denial reason named", results[0].Detail)
		}
	})

	t.Run("undecided stops the step without reporting a refusal", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision {
			return orgaccess.Decision{Outcome: orgaccess.DecisionUndecided, Reason: orgaccess.ReasonCandidatesUnknown}
		})
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("an undecided candidate set must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
		detail := results[0].Detail
		if !strings.Contains(detail, orgaccess.ReasonCandidatesUnknown) || strings.Contains(detail, "refuses") {
			t.Fatalf("detail=%q, want \"could not be decided\" rather than a refusal", detail)
		}
	})

	// Silence must not read as eligible. A plan whose approval eligibility was
	// never read stops on that step and names it, exactly as the runner refuses
	// an unattended run with no check configured at all.
	t.Run("an unread eligibility stops and names the capability", func(t *testing.T) {
		called, results, status := run(t, func(core.CanonicalID) orgaccess.Decision { return orgaccess.Decision{} })
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("an unread eligibility must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
		if !strings.Contains(results[0].Detail, string(operation)) {
			t.Fatalf("detail=%q, want the unread capability named", results[0].Detail)
		}
	})

	// Without a decision source the adapter is nil, and the runner's own
	// sentinel answers. The behaviour an unattended run already had is kept.
	t.Run("no decision source keeps the runner's own sentinel", func(t *testing.T) {
		called, results, status := run(t, nil)
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("a missing decision source must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
		if results[0].Detail != "no precondition check is configured" {
			t.Fatalf("detail=%q, want the runner's existing sentinel", results[0].Detail)
		}
	})
}

// This gate is one stop condition beside the others. A denied approval must not
// be the only thing that can stop a step, and a check with nothing to say must
// not hide it: the composed answer reports the first check that has something to
// say, and both orders are the caller's decision.
func TestOrgAccessPreconditionsComposedWithAPeriodCheck(t *testing.T) {
	operation := core.MustCanonicalID("org.approval.decide")
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{operation},
		Autonomy:   "unattended",
	}
	periodClosed := func(core.CanonicalID) string { return "the business period is closed" }
	decisions := func(core.CanonicalID) orgaccess.Decision {
		return orgaccess.Decision{Outcome: orgaccess.DecisionIneligible, Reason: orgaccess.ReasonSelfApproval}
	}

	// Approval first: the denial is reported and the period is not consulted.
	journal := &orgCaseJournal{}
	called := false
	step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
		called = true
		return execution.StepResult{Operation: string(op), Status: "resolved"}
	}
	_, results, err := execution.RunPlan(context.Background(), plan, []string{"CASE-B1"}, journal, step,
		execution.CombinePreconditions(execution.OrgAccessPreconditions(decisions), periodClosed))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if called || results[0].Detail == "" || !strings.Contains(results[0].Detail, orgaccess.ReasonSelfApproval) {
		t.Fatalf("the denial must be reported: called=%v results=%+v", called, results)
	}
	if strings.Contains(results[0].Detail, "period") {
		t.Fatalf("detail=%q, want only the first check that has something to say", results[0].Detail)
	}

	// Period first: the period is reported. Neither check overrides the other.
	journal = &orgCaseJournal{}
	called = false
	_, results, err = execution.RunPlan(context.Background(), plan, []string{"CASE-B2"}, journal, step,
		execution.CombinePreconditions(periodClosed, execution.OrgAccessPreconditions(decisions)))
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if called || !strings.Contains(results[0].Detail, "period is closed") {
		t.Fatalf("the period must be reported when it is composed first: called=%v results=%+v", called, results)
	}
}
