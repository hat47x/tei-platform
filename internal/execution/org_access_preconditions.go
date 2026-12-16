package execution

import (
	"strings"

	"tei/internal/core"
	"tei/internal/security/orgaccess"
)

// OrgAccessDecisions reports the approval eligibility decision the caller read
// for one capability of a run plan. It is the same shape as RuleDecisions: the
// plan asks about one capability at a time, so the function answers one at a
// time.
//
// A capability the caller has not read a decision for must answer the zero
// Decision. An empty Outcome is "nobody decided", which the adapter reports as a
// stop condition: reading silence as "eligible" would let a plan step run
// because a check was omitted.
type OrgAccessDecisions func(capabilityID core.CanonicalID) orgaccess.Decision

// reasons that stop a step, grouped by what they mean. The words are the
// orgaccess package's own codes, so a reader can follow one answer back to the
// rule that produced it without a second vocabulary.
//
// Which of these orgaccess actually writes today is a separate question from
// which ones this adapter classifies. DecideApproval assigns a reason in its
// own code for: case_changed, self_approval, separation_of_duties,
// candidates_unknown, candidates_cycle, delegation_ambiguous, delegation,
// not_eligible, and role/responsibility/supervisor (via candidateReason).
// The five entries ReasonNotCandidate, ReasonDelegationNotActive,
// ReasonDelegationCaseScope, ReasonDelegationTenantScope and
// ReasonDelegationAmountCap are DECLARED by orgaccess but never assigned
// anywhere in this repository; DecideApproval folds a delegation's term, scope
// and amount cap into "no surviving delegation", which it reports as
// not_eligible. They are classified here so that the day DecideApproval starts
// naming them, a step already stops with the precise word instead of falling
// through to "unclassified". That is a fail-safe, not a claim that the reason
// is reachable now.
var (
	// orgAccessRefusals are definite denials: the decision says this actor may
	// not approve this case, and a plan step that runs anyway would do the
	// thing that was refused.
	orgAccessRefusals = map[string]bool{
		orgaccess.ReasonCaseChanged:           true,
		orgaccess.ReasonSelfApproval:          true,
		orgaccess.ReasonSeparationOfDuties:    true,
		orgaccess.ReasonNotCandidate:          true,
		orgaccess.ReasonDelegationNotActive:   true,
		orgaccess.ReasonDelegationCaseScope:   true,
		orgaccess.ReasonDelegationTenantScope: true,
		orgaccess.ReasonDelegationAmountCap:   true,
		orgaccess.ReasonNotEligible:           true,
	}
	// orgAccessUndecided are answers that could not be reached. They stop an
	// unattended step exactly like a refusal does, but the record must say
	// which of the two happened.
	orgAccessUndecided = map[string]bool{
		orgaccess.ReasonCandidatesUnknown:   true,
		orgaccess.ReasonCandidatesCycle:     true,
		orgaccess.ReasonDelegationAmbiguous: true,
	}
	// orgAccessEligible are the reasons an approval decision can be eligible
	// by. They carry no permission; they name the basis the candidate set was
	// derived from.
	orgAccessEligible = map[string]bool{
		orgaccess.ReasonRole:           true,
		orgaccess.ReasonResponsibility: true,
		orgaccess.ReasonSupervisor:     true,
		orgaccess.ReasonDelegation:     true,
	}
)

// OrgAccessPreconditions adapts an organization approval eligibility decision to
// the run plan's stop condition. It is the same kind of adapter as
// RulePreconditions: it turns a read answer into "is there a reason this step
// must not run?".
//
// Eligible is not a permission. An eligible decision answers "" only because
// this gate has no objection; the operation's own authorization, the declared
// permissions and the runtime checks still apply, and a committed effect is not
// implied by passing this gate.
//
// A denial and an undecided answer both stop the step. They are reported
// differently, exactly as RulePreconditions reports them, because "the business
// condition is false" and "nobody could tell" are not the same record.
//
// Without a decision source the answer is nil, not a function that returns an
// empty reason: an empty reason means "met", and nobody has checked. A nil
// PreconditionFunc is "nothing is known", which an unattended run stops on.
func OrgAccessPreconditions(decisions OrgAccessDecisions) PreconditionFunc {
	if decisions == nil {
		return nil
	}
	return func(capabilityID core.CanonicalID) string {
		decision := decisions(capabilityID)
		reason := strings.TrimSpace(decision.Reason)
		switch {
		case decision.Outcome == orgaccess.DecisionEligible && orgAccessEligible[reason]:
			// The gate has no objection. Nothing more is claimed.
			return ""
		case orgAccessRefusals[reason]:
			return "organization approval eligibility refuses: " + reason
		case orgAccessUndecided[reason]:
			// A decision nobody could reach is not a decision that failed.
			// Saying so is the difference between "the actor may not approve"
			// and "the organization records could not answer".
			return "organization approval eligibility is undecided: " + reason
		case decision.Outcome == "":
			return "organization approval eligibility was not read: " + string(capabilityID)
		default:
			// An outcome or reason this adapter does not know is reported, not
			// treated as a pass. A new reason added to orgaccess must stop a
			// plan step until this adapter learns what it means.
			return "organization approval eligibility is unclassified: outcome=" +
				string(decision.Outcome) + " reason=" + reason
		}
	}
}
