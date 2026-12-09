package execution_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/failure"
	"tei/internal/semantic/validationeval"
)

// A run plan's precondition check reports the two ways a declared rule stops
// the plan as plain strings:
//
//   - a rule that does not hold ("the declared rule does not hold: ...")
//   - a rule nobody could decide ("the declared rule could not be decided: ...")
//
// The unified failure model classifies errors into business rejection,
// technical failure, and partial success, and answers retryability and effect
// unknownness per classification.
//
// Measured (2026-12-09) through the real RunPlan: when an unattended run stops
// on such a precondition, the run records `Status: "blocked"` with the string
// as its Detail, returns no error, and never touches the failure model —
// `failure.AsFailure` reports no Failure and every predicate
// (`IsBusinessRejection`, `IsTechnicalFailure`, `EffectMayBeUnknown`,
// `IsRetryable`) is false for the stop reason. That is the gap this test pins:
// a caller that wants to know whether the stop was a business rejection, a
// technical problem, or an unknown effect would have to parse the Detail
// string.
//
// The distinction matters because the two strings mean different things and
// the failure model's axes are exactly the axes that would carry it: a refusal
// is a business outcome, while an undecided rule is closer to "nobody could
// tell" (a re-run could answer it). Which classification each stop *should*
// map to is an owner decision this test deliberately does not make; see the
// design record's failure-model notes.
//
// Driving the real RunPlan is deliberate: if the stop starts carrying a
// `failure.Failure` (or the Detail gains a machine-readable axis), the
// assertions fail and name the change.
func TestRunPlanBlockedOnAnUndecidedRuleIsNotClassifiedByTheFailureModel(t *testing.T) {
	journal := &runJournal{}
	step := func(_ context.Context, operation core.CanonicalID) execution.StepResult {
		return execution.StepResult{Operation: string(operation), Status: "resolved"}
	}
	// The real precondition function, fed one undecided rule alone: with a
	// refusal alongside it, the refusal wording wins and the undecided branch
	// is not measured.
	decisions := execution.RuleDecisions(func(capabilityID core.CanonicalID) []execution.RuleDecision {
		return []execution.RuleDecision{
			{Rule: "sales.r2", Answer: validationeval.TriMaybe,
				Reason: "value-null (attribute sales.order_line.quantity)"},
		}
	})
	precondition := execution.RulePreconditions(decisions)

	// `RunPlan` stops only when the plan is unattended: an attended run is
	// handled by a person, so the precondition reason is recorded but the run
	// proceeds. Drive the unattended case, which is the one this record is
	// about.
	plan := closePlan()
	plan.Autonomy = "unattended"

	_, results, err := execution.RunPlan(context.Background(), plan, []string{"2026-10"},
		journal, step, precondition)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("the unattended run produced no blocked step")
	}
	blocked := results[0]
	if blocked.Status != "blocked" {
		t.Fatalf("status=%q, want blocked: %+v", blocked.Status, blocked)
	}
	// The stop reason names the undecided rule, not a refusal: the wording is
	// the only distinction a caller has today.
	if !strings.Contains(blocked.Detail, "could not be decided") {
		t.Fatalf("detail=%q, want the undecided wording", blocked.Detail)
	}

	// The stop reason is a plain string: the failure model has nothing to say
	// about it.
	err = errors.New(blocked.Detail)
	if _, isFailure := failure.AsFailure(err); isFailure {
		t.Fatalf("the blocked detail %q classified as a failure.Failure; the precondition stop now carries the failure model's axes, so the design record's failure-model notes can state which axis each stop maps to", blocked.Detail)
	}
	if failure.IsBusinessRejection(err) {
		t.Fatalf("the blocked detail %q classified as a business rejection; the precondition stop now carries a business outcome", blocked.Detail)
	}
	if failure.IsTechnicalFailure(err) {
		t.Fatalf("the blocked detail %q classified as a technical failure", blocked.Detail)
	}
	if failure.EffectMayBeUnknown(err) {
		t.Fatalf("the blocked detail %q classified with an unknown effect", blocked.Detail)
	}
	if failure.IsRetryable(err) {
		t.Fatalf("the blocked detail %q classified as retryable", blocked.Detail)
	}
}
