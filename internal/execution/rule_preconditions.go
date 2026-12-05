package execution

import (
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic/validationeval"
)

// RuleDecision is one declared rule's answer about one capability. The rule is
// named by the identity the operation surface carries, and the answer is the
// three-valued result a reader decides.
//
// A rule that could not be decided is NOT the same as a rule that does not
// hold. `TriMaybe` means the reader could not answer; reporting it as a refusal
// would turn "nobody could tell" into "the business condition failed".
type RuleDecision struct {
	Rule   core.CanonicalID
	Answer validationeval.Tri
	// Reason is why the rule could not be decided, or why it does not hold.
	// It is reported as-is, so an operator can see which rule the plan stopped
	// on. It is never the rule's own secret text.
	Reason string
}

// RuleDecisions reports the decisions for one capability's declared rules. A
// capability with no declared rules returns no decisions; the caller reads that
// as "nothing to check", never as "every rule holds".
type RuleDecisions func(capabilityID core.CanonicalID) []RuleDecision

// RulePreconditions adapts declared rule decisions to the run plan's
// precondition check.
//
// The run plan asks one question per step: "is there a reason this step must not
// run?" A rule that does not hold is such a reason. A rule that could not be
// decided is also a reason, and it must be reported as "could not be decided",
// not as a refusal: an unattended run that cannot tell whether a rule holds must
// stop rather than act, but the record has to say which of the two happened.
//
// The answer is the same for every capability the plan names, so a rule id that
// the surface does not carry for this capability is not consulted.
//
// Without a decision source the answer is nil, not a function that returns an
// empty reason: an empty reason means "met", and nobody has checked. A nil
// PreconditionFunc is "nothing is known", which an unattended run stops on.
func RulePreconditions(decisions RuleDecisions) PreconditionFunc {
	if decisions == nil {
		return nil
	}
	return func(capabilityID core.CanonicalID) string {
		found := decisions(capabilityID)
		if len(found) == 0 {
			return ""
		}
		// Report in a stable order so two runs of the same plan explain
		// themselves the same way, and so a test can pin the whole answer.
		sorted := append([]RuleDecision(nil), found...)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].Rule < sorted[j].Rule
		})
		var refusals, undecided []string
		for _, decision := range sorted {
			switch decision.Answer {
			case validationeval.TriNo:
				refusals = append(refusals, reasonFor(decision))
			case validationeval.TriMaybe:
				undecided = append(undecided, reasonFor(decision))
			}
		}
		switch {
		case len(refusals) > 0:
			return "the declared rule does not hold: " + strings.Join(refusals, "; ")
		case len(undecided) > 0:
			// A rule nobody could decide is not a rule that failed. Saying so
			// is the difference between "the business condition is false" and
			// "the reader could not answer".
			return "the declared rule could not be decided: " + strings.Join(undecided, "; ")
		}
		return ""
	}
}

// reasonFor names one rule and why it answered as it did.
func reasonFor(decision RuleDecision) string {
	if decision.Reason == "" {
		return string(decision.Rule)
	}
	return string(decision.Rule) + " (" + decision.Reason + ")"
}
