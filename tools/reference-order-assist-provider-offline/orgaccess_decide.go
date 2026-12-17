// Org-access gated business operation for the order-assist approval.
//
// The org-access decision answers "who may be recorded as approver" and the
// existing Server.Decide performs the business operation and its transaction.
// This function keeps the answers separate: an ineligible org-access result
// never reaches Server.Decide, and a Server.Decide refusal is an execution /
// business error, not an org-access denial.
package orderassistoffline

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tei/internal/security/orgaccess"
)

// BusinessCommitStatus distinguishes an operation that was never invoked,
// a successful approval action commit, an expected business refusal whose
// audit event committed (without an approval action), and an unknown outcome.
type BusinessCommitStatus string

const (
	BusinessNotAttempted      BusinessCommitStatus = "not-attempted"
	BusinessApprovalCommitted BusinessCommitStatus = "approval-committed"
	BusinessRefusalRecorded   BusinessCommitStatus = "refusal-recorded"
	BusinessCommitUnknown     BusinessCommitStatus = "unknown"
)

// OrgAccessEligibilityScope states the strength of the org-access result.
// The current Dataset is an explicit preflight snapshot, not a runtime Grant.
type OrgAccessEligibilityScope string

const (
	EligibilityPreflightOnly OrgAccessEligibilityScope = "preflight-only"
)

// OrgAccessDecisionOutcome contains the separate evidence levels for one
// approval attempt. Eligibility is not a Grant or a commit receipt. Before and
// After are independent case reads, not the transaction snapshot itself.
type OrgAccessDecisionOutcome struct {
	Candidates       orgaccess.CandidateSet    `json:"candidates"`
	Eligibility      orgaccess.Decision        `json:"eligibility"`
	EligibilityScope OrgAccessEligibilityScope `json:"eligibilityScope"`
	Commit           BusinessCommitStatus      `json:"commit"`
	Before           *CaseState                `json:"before,omitempty"`
	After            *CaseState                `json:"after,omitempty"`
}

// OrganizationDatasetLoader is the existing orgaccess PostgreSQL loader
// contract. The business tool consumes the Dataset without owning its schema or
// reader implementation.
type OrganizationDatasetLoader interface {
	LoadDataset(context.Context) (orgaccess.Dataset, error)
}

// DecideThroughOrgAccessFromDatabase loads the organization Dataset from the
// existing loader, then performs the same preflight and delegates the actual
// commit to Server.Decide. Organization and oapo reads remain distinct
// snapshots; callers must not elevate the preflight to an atomic Grant.
func (s *Server) DecideThroughOrgAccessFromDatabase(
	ctx context.Context,
	db CaseDatabase,
	binding OrgAccessBinding,
	organization OrganizationDatasetLoader,
	d Decision,
	asOf time.Time,
) (OrgAccessDecisionOutcome, error) {
	if ctx == nil || s == nil || s.Pool == nil || organization == nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, fmt.Errorf("org-access database binding needs a context, server pool and organization Dataset loader")
	}
	dataset, err := organization.LoadDataset(ctx)
	if err != nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, fmt.Errorf("load organization Dataset: %w", err)
	}
	return s.DecideThroughOrgAccess(ctx, db, binding, dataset, d, asOf)
}

// DecideThroughOrgAccess evaluates organization eligibility and, only if the
// result is eligible, invokes the existing order-assist business operation.
// The existing Server.Decide remains responsible for its current runtime
// authorization, quote-revision, SoD, audit and transactional commit checks.
//
// This preflight is intentionally not an atomic lease on organization state:
// the caller-supplied Dataset is read before Server.Decide begins its
// transaction. Callers must not interpret it as a Grant or as proof that the
// organization data remained unchanged until commit.
func (s *Server) DecideThroughOrgAccess(
	ctx context.Context,
	db CaseDatabase,
	binding OrgAccessBinding,
	dataset orgaccess.Dataset,
	d Decision,
	asOf time.Time,
) (OrgAccessDecisionOutcome, error) {
	if ctx == nil || s == nil || s.Pool == nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, fmt.Errorf("org-access decision needs a server pool")
	}
	if d.Decision != "approve" {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, fmt.Errorf("org-access decision supports approve only, got %q", d.Decision)
	}
	record, policy, delegationRecords, err := db.LoadCase(ctx, d.CaseID)
	if err != nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, err
	}
	approvalCase, approvalPolicy, err := binding.Case(record, policy)
	if err != nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, err
	}
	delegations, err := binding.Delegations(delegationRecords)
	if err != nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, err
	}
	person, ok := binding.PersonByPrincipal[d.Actor]
	if !ok || person == "" {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, fmt.Errorf("org-access decision: actor principal %q has no Person mapping", d.Actor)
	}
	eligibility, err := orgaccess.DecideApproval(dataset, delegations, orgaccess.ApprovalRequest{
		Case:                approvalCase,
		Actor:               person,
		Action:              "approve",
		ExpectedQuoteDigest: d.IfMatch,
		Policy:              approvalPolicy,
		AsOf:                asOf,
	})
	if err != nil {
		return OrgAccessDecisionOutcome{Commit: BusinessNotAttempted}, err
	}
	outcome := OrgAccessDecisionOutcome{
		Candidates:       eligibility.Candidates,
		Eligibility:      eligibility,
		EligibilityScope: EligibilityPreflightOnly,
		Commit:           BusinessNotAttempted,
	}
	if eligibility.Outcome != orgaccess.DecisionEligible {
		return outcome, nil
	}
	before, err := s.Case(ctx, d.CaseID)
	if err != nil {
		return outcome, err
	}
	outcome.Before = &before
	// The status is raised to "unknown" *before* the operation is invoked, so a
	// crash mid-invocation cannot be misread as "not-attempted".
	//
	// Server.Decide's refuse helper commits a decision-refused event before it
	// returns one of the business sentinels in isCommittedRefusal, so those
	// errors mean the refusal audit record exists while no approval_action was
	// written. Any other error may have left the transaction outcome uncertain,
	// and must not be read as either a committed refusal or a clean rollback.
	// Neither case licenses a blind retry: re-run the same operation only after
	// an independent lookup of the case's current actions.
	outcome.Commit = BusinessCommitUnknown
	if err := s.Decide(ctx, d); err != nil {
		if isCommittedRefusal(err) {
			// Server.Decide's refuse helper writes a decision-refused event and
			// commits that transaction before returning these business sentinels.
			outcome.Commit = BusinessRefusalRecorded
		} else {
			// Runtime or database errors may leave the transaction outcome
			// unknown; do not make an unconditional retry recommendation.
			outcome.Commit = BusinessCommitUnknown
		}
		return outcome, err
	}
	// A nil return from Server.Decide means its approval transaction committed.
	// The following Case read is observational and may fail independently.
	outcome.Commit = BusinessApprovalCommitted
	after, err := s.Case(ctx, d.CaseID)
	if err != nil {
		return outcome, err
	}
	outcome.After = &after
	return outcome, nil
}

// isCommittedRefusal lists the sentinels returned by Server.Decide's refusal
// helper after it has written and committed the decision-refused event.
func isCommittedRefusal(err error) bool {
	for _, refusal := range []error{
		ErrStaleQuote,
		ErrQuoteNotValid,
		ErrWrongStage,
		ErrCaseClosed,
		ErrNotAuthorized,
		ErrDelegationOutOfTerm,
		ErrSelfApproval,
		ErrSoDConflict,
		ErrCreditNotReady,
		ErrNoSendback,
		ErrDelegationOverCap,
		ErrDelegationOutOfScope,
	} {
		if errors.Is(err, refusal) {
			return true
		}
	}
	return false
}
