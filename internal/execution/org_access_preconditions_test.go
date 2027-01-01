package execution_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/security/orgaccess"
)

// The expected answers below are the orgaccess package's own reason vocabulary
// read as a run-plan stop condition, not a restatement of this adapter's code:
// an eligible decision has no objection, a definite denial stops the step, and
// an answer nobody could reach stops it as "could not be decided" rather than as
// a refusal.
func TestOrgAccessPreconditionsAnswersTheEligibilityVocabulary(t *testing.T) {
	const capability = "org.approval.decide"

	for _, tc := range []struct {
		name     string
		outcome  orgaccess.DecisionOutcome
		reason   string
		wantStop bool
		wantWord string
	}{
		// Eligible: the gate has no objection. It grants nothing.
		{"eligible by role", orgaccess.DecisionEligible, orgaccess.ReasonRole, false, ""},
		{"eligible by responsibility", orgaccess.DecisionEligible, orgaccess.ReasonResponsibility, false, ""},
		{"eligible by supervisor", orgaccess.DecisionEligible, orgaccess.ReasonSupervisor, false, ""},
		{"eligible by delegation", orgaccess.DecisionEligible, orgaccess.ReasonDelegation, false, ""},

		// Definite denials stop the step and say so. The first four are reasons
		// DecideApproval actually writes today.
		{"self approval", orgaccess.DecisionIneligible, orgaccess.ReasonSelfApproval, true, "refuses"},
		{"separation of duties", orgaccess.DecisionIneligible, orgaccess.ReasonSeparationOfDuties, true, "refuses"},
		{"case changed", orgaccess.DecisionIneligible, orgaccess.ReasonCaseChanged, true, "refuses"},
		{"not eligible", orgaccess.DecisionIneligible, orgaccess.ReasonNotEligible, true, "refuses"},

		// Reasons orgaccess DECLARES but does not write today: DecideApproval
		// folds a delegation's term, scope and amount cap into "no surviving
		// delegation" (not_eligible). They are asserted here so the day
		// DecideApproval starts naming them, the step already stops instead of
		// falling through to "unclassified". These rows are a fail-safe, not a
		// claim that the reason is reachable now.
		{"not a candidate", orgaccess.DecisionIneligible, orgaccess.ReasonNotCandidate, true, "refuses"},
		{"delegation not active", orgaccess.DecisionIneligible, orgaccess.ReasonDelegationNotActive, true, "refuses"},
		{"delegation out of case scope", orgaccess.DecisionIneligible, orgaccess.ReasonDelegationCaseScope, true, "refuses"},
		{"delegation out of tenant scope", orgaccess.DecisionIneligible, orgaccess.ReasonDelegationTenantScope, true, "refuses"},
		{"delegation over amount cap", orgaccess.DecisionIneligible, orgaccess.ReasonDelegationAmountCap, true, "refuses"},

		// Undecided: stops the step, but is not reported as a refusal.
		{"candidates unknown", orgaccess.DecisionUndecided, orgaccess.ReasonCandidatesUnknown, true, "undecided"},
		{"candidates cycle", orgaccess.DecisionUndecided, orgaccess.ReasonCandidatesCycle, true, "undecided"},
		{"delegation ambiguous", orgaccess.DecisionUndecided, orgaccess.ReasonDelegationAmbiguous, true, "undecided"},

		// Nothing was read: silence must not read as eligible.
		{"no decision read", "", "", true, "was not read"},

		// A reason this adapter has not been taught stops the step rather than
		// passing it, so a new orgaccess reason cannot silently widen a plan.
		{"unclassified new reason", orgaccess.DecisionUndecided, "a_reason_added_later", true, "unclassified"},
		// An eligible outcome carrying a reason the vocabulary does not name is
		// also unclassified: the outcome alone is not the answer.
		{"eligible with unclassified reason", orgaccess.DecisionEligible, "a_reason_added_later", true, "unclassified"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := execution.OrgAccessPreconditions(func(core.CanonicalID) orgaccess.Decision {
				return orgaccess.Decision{Outcome: tc.outcome, Reason: tc.reason}
			})
			reason := check(capability)
			if !tc.wantStop {
				if reason != "" {
					t.Fatalf("an eligible decision must not stop the step: reason=%q", reason)
				}
				return
			}
			if reason == "" {
				t.Fatalf("outcome=%s reason=%q must stop the step", tc.outcome, tc.reason)
			}
			if !strings.Contains(reason, tc.wantWord) {
				t.Fatalf("reason=%q, want it to say %q", reason, tc.wantWord)
			}
			if tc.outcome != orgaccess.DecisionIneligible && strings.Contains(reason, "refuses") {
				t.Fatalf("reason=%q reports a refusal that the decision does not claim", reason)
			}
		})
	}
}

// Without a decision source there is no check at all, which for an unattended
// plan is not enough to run. An empty reason means "met" and nobody checked.
func TestOrgAccessPreconditionsWithoutDecisionsIsNotAPass(t *testing.T) {
	if check := execution.OrgAccessPreconditions(nil); check != nil {
		t.Fatalf("a nil decision source must produce a nil PreconditionFunc, got a function")
	}
}

// The adapter answers one capability. A plan naming a capability the caller has
// not read must stop on that capability by name, so the record points at the
// step that was never checked.
func TestOrgAccessPreconditionsNamesTheUnreadCapability(t *testing.T) {
	check := execution.OrgAccessPreconditions(func(id core.CanonicalID) orgaccess.Decision {
		if id == "org.approval.decide" {
			return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
		}
		return orgaccess.Decision{}
	})
	if reason := check("org.approval.decide"); reason != "" {
		t.Fatalf("the read capability must not stop: reason=%q", reason)
	}
	reason := check("org.case.transfer")
	if reason == "" || !strings.Contains(reason, "org.case.transfer") {
		t.Fatalf("reason=%q, want the unread capability named", reason)
	}
}

// This gate is meant to run beside the other checks, not instead of them. An
// eligible answer must not swallow a later refusal, and the order of
// composition is the caller's decision.
func TestOrgAccessPreconditionsComposesWithAnotherCheck(t *testing.T) {
	eligible := execution.OrgAccessPreconditions(func(core.CanonicalID) orgaccess.Decision {
		return orgaccess.Decision{Outcome: orgaccess.DecisionEligible, Reason: orgaccess.ReasonRole}
	})
	periodClosed := func(core.CanonicalID) string { return "the period is closed" }

	combined := execution.CombinePreconditions(eligible, periodClosed)
	if reason := combined("org.approval.decide"); !strings.Contains(reason, "period is closed") {
		t.Fatalf("reason=%q, want the later check's refusal to survive", reason)
	}

	reversed := execution.CombinePreconditions(periodClosed, eligible)
	if reason := reversed("org.approval.decide"); !strings.Contains(reason, "period is closed") {
		t.Fatalf("reason=%q, want the period named when it is composed first", reason)
	}
}

// A refusal from this gate must survive being composed after a check that has
// nothing to say, so the denial is the answer the reader sees.
func TestOrgAccessPreconditionsRefusalSurvivesAPassingEarlierCheck(t *testing.T) {
	nothingToSay := func(core.CanonicalID) string { return "" }
	denied := execution.OrgAccessPreconditions(func(core.CanonicalID) orgaccess.Decision {
		return orgaccess.Decision{Outcome: orgaccess.DecisionIneligible, Reason: orgaccess.ReasonSelfApproval}
	})

	reason := execution.CombinePreconditions(nothingToSay, denied)("org.approval.decide")
	if reason == "" || !strings.Contains(reason, orgaccess.ReasonSelfApproval) {
		t.Fatalf("reason=%q, want the self-approval denial to survive", reason)
	}
}
