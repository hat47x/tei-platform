package orgaccess

import (
	"fmt"
	"strings"
	"time"
)

// DecisionOutcome is the result of an approval eligibility decision.
// "eligible" is not a Grant, an Effect or a receipt.
type DecisionOutcome string

const (
	DecisionEligible   DecisionOutcome = "eligible"
	DecisionIneligible DecisionOutcome = "ineligible"
	DecisionUndecided  DecisionOutcome = "undecided"
)

// Decision reasons. A denial is data, not an execution error.
const (
	ReasonCaseChanged           = "case_changed"
	ReasonSelfApproval          = "self_approval"
	ReasonSeparationOfDuties    = "separation_of_duties"
	ReasonNotCandidate          = "not_candidate"
	ReasonCandidatesUnknown     = "candidates_unknown"
	ReasonCandidatesCycle       = "candidates_cycle"
	ReasonDelegationAmbiguous   = "delegation_ambiguous"
	ReasonDelegationNotActive   = "delegation_not_active"
	ReasonDelegationCaseScope   = "delegation_case_scope"
	ReasonDelegationTenantScope = "delegation_tenant_scope"
	ReasonDelegationAmountCap   = "delegation_amount_cap"
	ReasonNotEligible           = "not_eligible"
	ReasonRole                  = "role"
	ReasonResponsibility        = "responsibility"
	ReasonSupervisor            = "supervisor"
	ReasonDelegation            = "delegation"
)

// Decision is the answer to one approval eligibility question. The
// CandidateSet is included so a caller can audit the derivation even when the
// answer is a denial.
type Decision struct {
	Outcome      DecisionOutcome
	Reason       string
	Candidates   CandidateSet
	Bases        []CandidateBasis
	DelegationID string
	OnBehalfOf   PersonID
}

// ApprovalRequest is one approval eligibility question. ExpectedQuoteDigest
// is the case content the caller pinned; it is mandatory so an approval is
// never evaluated against an unpinned revision.
type ApprovalRequest struct {
	Case                Case
	Actor               PersonID
	Action              string
	ExpectedQuoteDigest string
	Policy              ApprovalPolicy
	AsOf                time.Time
}

// DecideApproval decides whether Actor may be recorded as approver for the
// case at AsOf. It derives candidates first, then applies self-approval,
// separation-of-duties and explicit delegation checks. It never issues a
// Grant and never treats a candidate or a delegation as a current Host
// authority beyond this decision.
func DecideApproval(data Dataset, delegations []Delegation, req ApprovalRequest) (Decision, error) {
	if req.AsOf.IsZero() {
		return Decision{}, fmt.Errorf("orgaccess: approval decision requires a time")
	}
	if err := validateCase(req.Case); err != nil {
		return Decision{}, err
	}
	if strings.TrimSpace(string(req.Actor)) == "" {
		return Decision{}, fmt.Errorf("orgaccess: approval actor is empty")
	}
	if req.Action != "approve" {
		return Decision{}, fmt.Errorf("orgaccess: unsupported approval action %q", req.Action)
	}
	if strings.TrimSpace(req.ExpectedQuoteDigest) == "" {
		return Decision{}, fmt.Errorf("orgaccess: expected quote digest is empty")
	}

	affiliations := indexAffiliations(data, req.AsOf)
	candidates, err := resolveCandidates(data, req.Case, req.Policy, req.AsOf, affiliations)
	if err != nil {
		return Decision{}, err
	}
	decision := Decision{Candidates: candidates}

	if req.ExpectedQuoteDigest != req.Case.QuoteDigest {
		decision.Outcome = DecisionIneligible
		decision.Reason = ReasonCaseChanged
		return decision, nil
	}

	// Self-approval and separation of duties are definite violations. They are
	// decided before an incomplete candidate set can turn the answer into
	// "undecided": a known violation must not be hidden by missing data.
	if req.Actor == req.Case.Applicant {
		decision.Outcome = DecisionIneligible
		decision.Reason = ReasonSelfApproval
		return decision, nil
	}

	if hasActiveRole(data, req.Actor, req.Policy.ExcludedRoles, req.AsOf) {
		decision.Outcome = DecisionIneligible
		decision.Reason = ReasonSeparationOfDuties
		return decision, nil
	}

	switch candidates.Status {
	case CandidatesUnknown:
		decision.Outcome = DecisionUndecided
		decision.Reason = ReasonCandidatesUnknown
		return decision, nil
	case CandidatesCycle:
		decision.Outcome = DecisionUndecided
		decision.Reason = ReasonCandidatesCycle
		return decision, nil
	}

	if candidates.HasCandidate(req.Actor) {
		decision.Outcome = DecisionEligible
		decision.Reason = candidateReason(candidates.BasesOf(req.Actor))
		decision.Bases = candidates.BasesOf(req.Actor)
		return decision, nil
	}

	// Delegation supplies a candidate basis, not a current affiliation.
	// Use the same Person and membership facts as direct candidacy.
	if !affiliations.active[req.Actor] {
		decision.Outcome = DecisionIneligible
		decision.Reason = ReasonNotEligible
		return decision, nil
	}

	active := ActiveDelegations(delegations, req.AsOf)
	survivors := make([]Delegation, 0, len(active))
	for _, delegation := range active {
		if delegation.Agent != req.Actor {
			continue
		}
		if delegation.Role != req.Policy.RequiredRole || delegation.Action != req.Action {
			continue
		}
		// The grantor must itself be a candidate at the decision time.
		// A delegation from a person who has left the organization, or whose
		// approval role no longer resolves, does not survive.
		if !candidates.HasCandidate(delegation.Grantor) {
			continue
		}
		// The grantor remains the decision principal for eligibility. A
		// delegation does not bypass role-based separation of duties.
		if hasActiveRole(data, delegation.Grantor, req.Policy.ExcludedRoles, req.AsOf) {
			continue
		}
		if delegation.Grantor == req.Case.Applicant {
			continue
		}
		if delegation.CaseScope != "" && delegation.CaseScope != req.Case.ID {
			continue
		}
		if delegation.TenantScope != "" && delegation.TenantScope != req.Case.Tenant {
			continue
		}
		if delegation.AmountCapMinor != nil && req.Case.AmountMinor > *delegation.AmountCapMinor {
			continue
		}
		survivors = append(survivors, delegation)
	}

	switch len(survivors) {
	case 1:
		decision.Outcome = DecisionEligible
		decision.Reason = ReasonDelegation
		decision.DelegationID = survivors[0].ID
		decision.OnBehalfOf = survivors[0].Grantor
		return decision, nil
	case 0:
		decision.Outcome = DecisionIneligible
		decision.Reason = ReasonNotEligible
		return decision, nil
	default:
		// Never pick one of several grantors silently. The caller must
		// resolve which "on behalf of" is recorded.
		decision.Outcome = DecisionUndecided
		decision.Reason = ReasonDelegationAmbiguous
		return decision, nil
	}
}

func candidateReason(bases []CandidateBasis) string {
	for _, wanted := range []CandidateBasis{BasisRole, BasisResponsibility, BasisSupervisor} {
		for _, basis := range bases {
			if basis == wanted {
				switch wanted {
				case BasisRole:
					return ReasonRole
				case BasisResponsibility:
					return ReasonResponsibility
				case BasisSupervisor:
					return ReasonSupervisor
				}
			}
		}
	}
	return ReasonNotEligible
}

func hasActiveRole(data Dataset, person PersonID, excluded []RoleID, asOf time.Time) bool {
	if len(excluded) == 0 {
		return false
	}
	excludedSet := map[RoleID]bool{}
	for _, role := range excluded {
		excludedSet[role] = true
	}
	for _, assignment := range data.RoleAssignments {
		if assignment.PersonID != person {
			continue
		}
		if !excludedSet[assignment.RoleID] {
			continue
		}
		if assignment.Period.ContainsHalfOpen(asOf) {
			return true
		}
	}
	return false
}
