package execution_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/semantic/validationeval"
)

// RulePreconditions is meant to run beside the period and effect checks, not
// instead of them. This pins that the composition reports the first check that
// has something to say, so a rule refusal cannot hide a closed period (or the
// other way round) just because it happened to be composed first.
func TestRulePreconditionsComposesWithAnotherCheck(t *testing.T) {
	ruleCheck := execution.RulePreconditions(func(core.CanonicalID) []execution.RuleDecision {
		return []execution.RuleDecision{{
			Rule:   "sales.order.quantity_positive",
			Answer: validationeval.TriNo,
			Reason: "quantity is 0",
		}}
	})
	periodCheck := func(core.CanonicalID) string { return "the period is closed" }

	// Rule first: the rule's reason wins, and the period is not reported.
	combined := execution.CombinePreconditions(ruleCheck, periodCheck)
	reason := combined("sales.close")
	if !strings.Contains(reason, "quantity_positive") {
		t.Fatalf("reason=%q, want the rule named when it is composed first", reason)
	}

	// Period first: the period's reason wins. The order of composition is the
	// caller's decision, and both are answers, not a silent override.
	reversed := execution.CombinePreconditions(periodCheck, ruleCheck)
	reason = reversed("sales.close")
	if !strings.Contains(reason, "period is closed") {
		t.Fatalf("reason=%q, want the period named when it is composed first", reason)
	}
}

// A rule that holds must not stop the composed check from reporting another
// check's refusal. An adapter that answered "fine" for every capability would
// pass its own tests and still swallow the period check by sitting first.
func TestRulePreconditionsDoesNotSwallowALaterCheck(t *testing.T) {
	holds := execution.RulePreconditions(func(core.CanonicalID) []execution.RuleDecision {
		return []execution.RuleDecision{{Rule: "a.rule", Answer: validationeval.TriYes}}
	})
	refuses := func(core.CanonicalID) string { return "the period is closed" }

	combined := execution.CombinePreconditions(holds, refuses)
	if reason := combined("sales.close"); !strings.Contains(reason, "period is closed") {
		t.Fatalf("reason=%q, want the later check's refusal to survive", reason)
	}
}

// When every composed check says nothing, the composition says nothing. That is
// the only reading under which "no reason" means "nothing objected".
func TestComposedRulePreconditionsSaysNothingWhenEveryCheckHolds(t *testing.T) {
	holds := execution.RulePreconditions(func(core.CanonicalID) []execution.RuleDecision {
		return []execution.RuleDecision{{Rule: "a.rule", Answer: validationeval.TriYes}}
	})
	open := func(core.CanonicalID) string { return "" }

	combined := execution.CombinePreconditions(holds, open)
	if reason := combined("sales.close"); reason != "" {
		t.Fatalf("reason=%q, want none when every check holds", reason)
	}
}

// An explicitly requested but missing observation invalidates the composition.
func TestNilRuleSourceInvalidatesTheWholeComposition(t *testing.T) {
	period := func(core.CanonicalID) string { return "the period is closed" }
	if execution.CombinePreconditions(execution.RulePreconditions(nil), period) != nil {
		t.Fatal("a missing rule source must not be skipped")
	}
	if execution.CombinePreconditions(period, execution.RulePreconditions(nil)) != nil {
		t.Fatal("a missing rule source must not be skipped in reverse order")
	}
}
