package execution_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/semantic/validationeval"
)

// decisions returns a RuleDecisions that answers for every capability with the
// same list. A test states the answer once; the adapter is what is under test.
func decisions(answer ...execution.RuleDecision) execution.RuleDecisions {
	return func(core.CanonicalID) []execution.RuleDecision { return answer }
}

// A rule that holds is not a reason to stop. The plan must run.
func TestRulePreconditionsSaysNothingWhenEveryRuleHolds(t *testing.T) {
	check := execution.RulePreconditions(decisions(
		execution.RuleDecision{Rule: "sales.order.quantity_positive", Answer: validationeval.TriYes},
	))
	if reason := check("sales.close"); reason != "" {
		t.Fatalf("reason=%q, want none when every rule holds", reason)
	}
}

// A rule that does not hold is the reason the step must not run.
func TestRulePreconditionsNamesARuleThatDoesNotHold(t *testing.T) {
	check := execution.RulePreconditions(decisions(
		execution.RuleDecision{
			Rule:   "sales.order.quantity_positive",
			Answer: validationeval.TriNo,
			Reason: "quantity is 0",
		},
	))
	reason := check("sales.close")
	if !strings.Contains(reason, "does not hold") {
		t.Fatalf("reason=%q, want it to say the rule does not hold", reason)
	}
	if !strings.Contains(reason, "sales.order.quantity_positive") {
		t.Fatalf("reason=%q, want it to name the rule", reason)
	}
	if !strings.Contains(reason, "quantity is 0") {
		t.Fatalf("reason=%q, want it to carry the rule's own reason", reason)
	}
}

// A rule nobody could decide is NOT a rule that failed. Reporting it as a
// refusal would turn "no reader could answer" into "the business condition is
// false", which is a different claim.
func TestRulePreconditionsSeparatesUndecidedFromRefused(t *testing.T) {
	check := execution.RulePreconditions(decisions(
		execution.RuleDecision{
			Rule:   "sales.order.quantity_positive",
			Answer: validationeval.TriMaybe,
			Reason: "the quantity column was not read",
		},
	))
	reason := check("sales.close")
	if !strings.Contains(reason, "could not be decided") {
		t.Fatalf("reason=%q, want it to say the rule could not be decided", reason)
	}
	if strings.Contains(reason, "does not hold") {
		t.Fatalf("reason=%q, want it NOT to read as a refusal", reason)
	}
}

// When both kinds of answer are present, a refusal is reported: it is the
// stronger, certain reason, and it is the one an operator must act on.
func TestRulePreconditionsPrefersACertainRefusal(t *testing.T) {
	check := execution.RulePreconditions(decisions(
		execution.RuleDecision{Rule: "a.rule", Answer: validationeval.TriMaybe, Reason: "unread"},
		execution.RuleDecision{Rule: "b.rule", Answer: validationeval.TriNo, Reason: "false"},
	))
	reason := check("sales.close")
	if !strings.Contains(reason, "does not hold") {
		t.Fatalf("reason=%q, want the certain refusal", reason)
	}
	if !strings.Contains(reason, "b.rule") {
		t.Fatalf("reason=%q, want it to name b.rule", reason)
	}
	if strings.Contains(reason, "a.rule") {
		t.Fatalf("reason=%q, want the undecided rule left out of a refusal", reason)
	}
}

// Every refusal is reported, not just the first. A caller that fixes one rule
// and runs again must not discover the next one only then.
func TestRulePreconditionsReportsEveryRefusal(t *testing.T) {
	check := execution.RulePreconditions(decisions(
		execution.RuleDecision{Rule: "b.rule", Answer: validationeval.TriNo},
		execution.RuleDecision{Rule: "a.rule", Answer: validationeval.TriNo},
	))
	reason := check("sales.close")
	first, second := strings.Index(reason, "a.rule"), strings.Index(reason, "b.rule")
	if first < 0 || second < 0 {
		t.Fatalf("reason=%q, want both rules named", reason)
	}
	if first > second {
		t.Fatalf("reason=%q, want the rules in a stable order", reason)
	}
}

// A capability with no declared rules is not a capability whose rules hold.
// Nobody asked; the adapter says nothing rather than inventing a pass.
func TestRulePreconditionsSaysNothingWithoutDeclaredRules(t *testing.T) {
	check := execution.RulePreconditions(func(core.CanonicalID) []execution.RuleDecision { return nil })
	if reason := check("sales.close"); reason != "" {
		t.Fatalf("reason=%q, want none without declared rules", reason)
	}
}

// With no decision source at all, the adapter is nil, not a check that answers
// "met". Nobody checked, so an unattended run must stop for lack of a check.
func TestRulePreconditionsIsNilWithoutASource(t *testing.T) {
	if check := execution.RulePreconditions(nil); check != nil {
		t.Fatal("RulePreconditions(nil) must be nil: an empty reason would read as \"every rule holds\"")
	}
	// Alone, it must reach the run plan as "no check configured".
	if execution.CombinePreconditions(execution.RulePreconditions(nil)) != nil {
		t.Fatal("a source-less rule check alone must leave the run plan with no precondition check")
	}
}
