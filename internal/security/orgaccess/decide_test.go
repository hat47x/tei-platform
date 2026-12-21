package orgaccess

import (
	"testing"
	"time"
)

func approvalRequest(actor PersonID) ApprovalRequest {
	policy := basePolicy()
	policy.IncludeResponsibility = false
	return ApprovalRequest{
		Case:                baseCase(),
		Actor:               actor,
		Action:              "approve",
		ExpectedQuoteDigest: "sha256:1001",
		Policy:              policy,
		AsOf:                testTime,
	}
}

func TestDecideApprovalDirect(t *testing.T) {
	dataset := baseDataset()
	delegations := []Delegation{}

	// AP-01: an active candidate may approve.
	decision, err := DecideApproval(dataset, delegations, approvalRequest("p1"))
	if err != nil {
		t.Fatalf("AP-01: %v", err)
	}
	if decision.Outcome != DecisionEligible || decision.Reason != ReasonRole {
		t.Fatalf("AP-01: got %+v", decision)
	}
	if decision.Candidates.Status != CandidatesResolved {
		t.Fatalf("AP-01: candidates %+v", decision.Candidates)
	}

	// AP-02: responsibility-only candidate.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	responsibilityReq := approvalRequest("p3")
	responsibilityReq.Policy.IncludeResponsibility = true
	responsibilityReq.Case.Applicant = "p4"
	decision, err = DecideApproval(dataset, delegations, responsibilityReq)
	if err != nil {
		t.Fatalf("AP-02: %v", err)
	}
	if decision.Outcome != DecisionEligible || decision.Reason != ReasonResponsibility {
		t.Fatalf("AP-02: got %+v", decision)
	}

	// AP-03: a non-candidate is not eligible.
	decision, err = DecideApproval(baseDataset(), delegations, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-03: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonNotEligible {
		t.Fatalf("AP-03: got %+v", decision)
	}

	// AP-04: the applicant is refused even when they are a candidate.
	dataset = baseDataset()
	dataset.RoleAssignments = append(dataset.RoleAssignments, RoleAssignment{
		PersonID: "p3", RoleID: "approver", Period: openFrom(testTime),
	})
	decision, err = DecideApproval(dataset, delegations, approvalRequest("p3"))
	if err != nil {
		t.Fatalf("AP-04: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonSelfApproval {
		t.Fatalf("AP-04: got %+v", decision)
	}

	// AP-05: separation of duties (preparer role) is refused.
	dataset = baseDataset()
	dataset.RoleAssignments = append(dataset.RoleAssignments,
		RoleAssignment{PersonID: "p1", RoleID: "preparer", Period: openFrom(testTime)})
	policy := basePolicy()
	policy.ExcludedRoles = []RoleID{"preparer"}
	req := approvalRequest("p1")
	req.Policy = policy
	decision, err = DecideApproval(dataset, delegations, req)
	if err != nil {
		t.Fatalf("AP-05: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonSeparationOfDuties {
		t.Fatalf("AP-05: got %+v", decision)
	}
}

func TestDecideApprovalRevisionAndCandidates(t *testing.T) {
	// AP-06: a stale pinned digest is refused before eligibility.
	req := approvalRequest("p1")
	req.ExpectedQuoteDigest = "sha256:OLD"
	decision, err := DecideApproval(baseDataset(), nil, req)
	if err != nil {
		t.Fatalf("AP-06: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonCaseChanged {
		t.Fatalf("AP-06: got %+v", decision)
	}
	if decision.Candidates.Status != CandidatesResolved {
		t.Fatalf("AP-06: candidates should still be returned for audit: %+v", decision.Candidates)
	}

	// AP-07: an unresolved candidate set makes the answer undecided.
	dataset := baseDataset()
	dataset.OrgUnits = []OrgUnit{{ID: "u-sales", SupervisorID: "u-missing"}}
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	policy := basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	req = approvalRequest("p1")
	req.Policy = policy
	decision, err = DecideApproval(dataset, nil, req)
	if err != nil {
		t.Fatalf("AP-07: %v", err)
	}
	if decision.Outcome != DecisionUndecided || decision.Reason != ReasonCandidatesUnknown {
		t.Fatalf("AP-07: got %+v", decision)
	}

	// AP-08: a supervisor cycle makes the answer undecided.
	dataset = baseDataset()
	dataset.OrgUnits = []OrgUnit{
		{ID: "u-sales", SupervisorID: "u-div"},
		{ID: "u-div", SupervisorID: "u-sales"},
	}
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	policy = basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	req = approvalRequest("p1")
	req.Policy = policy
	decision, err = DecideApproval(dataset, nil, req)
	if err != nil {
		t.Fatalf("AP-08: %v", err)
	}
	if decision.Outcome != DecisionUndecided || decision.Reason != ReasonCandidatesCycle {
		t.Fatalf("AP-08: got %+v", decision)
	}

	// AP-09: empty pinned digest is a configuration defect, not an approval.
	req = approvalRequest("p1")
	req.ExpectedQuoteDigest = ""
	if _, err := DecideApproval(baseDataset(), nil, req); err == nil {
		t.Fatal("AP-09: expected an error for an empty pinned digest")
	}

	// AP-10: an unsupported action is refused.
	req = approvalRequest("p1")
	req.Action = "submit"
	if _, err := DecideApproval(baseDataset(), nil, req); err == nil {
		t.Fatal("AP-10: expected an error for an unsupported action")
	}
}

func TestDecideApprovalDelegation(t *testing.T) {
	dataset := baseDataset()
	cap := int64(500000)
	delegation := Delegation{
		ID: "del-01", Grantor: "p1", Agent: "p2", Role: "approver", Action: "approve",
		CaseScope: "case-1001", TenantScope: "tenant-a",
		From:           time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		To:             time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		AmountCapMinor: &cap,
	}
	active, err := GrantDelegation(nil, grantRequest(delegation), testTime)
	if err != nil {
		t.Fatalf("AP-11 setup: %v", err)
	}

	// AP-11: a valid delegation lets its agent approve, recording the grantor.
	decision, err := DecideApproval(dataset, active, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-11: %v", err)
	}
	if decision.Outcome != DecisionEligible || decision.Reason != ReasonDelegation ||
		decision.DelegationID != "del-01" || decision.OnBehalfOf != "p1" {
		t.Fatalf("AP-11: got %+v", decision)
	}

	t.Run("delegate must be a current organization person", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			actor PersonID
		}{
			{"unregistered", "unregistered"},
			{"affiliation ends at evaluation time", "p2"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				data := baseDataset()
				for i := range data.Memberships {
					if data.Memberships[i].PersonID == tc.actor {
						data.Memberships[i].Period = period(data.Memberships[i].Period.From, testTime)
					}
				}
				d := delegation
				d.Agent = tc.actor
				got, err := DecideApproval(data, []Delegation{d}, approvalRequest(tc.actor))
				if err != nil || got.Outcome != DecisionIneligible || got.Reason != ReasonNotEligible || got.OnBehalfOf != "" || got.DelegationID != "" {
					t.Fatalf("want no delegated eligibility: %+v, err=%v", got, err)
				}
				if !got.Candidates.HasCandidate("p1") {
					t.Fatalf("grantor must remain a candidate: %+v", got.Candidates)
				}
			})
		}
	})

	t.Run("grantor separation-of-duties remains enforced for delegate", func(t *testing.T) {
		data := baseDataset()
		data.RoleAssignments = append(data.RoleAssignments, RoleAssignment{PersonID: "p1", RoleID: "preparer", Period: openFrom(testTime)})
		delegateReq := approvalRequest("p2")
		delegateReq.Policy.ExcludedRoles = []RoleID{"preparer"}
		got, err := DecideApproval(data, active, delegateReq)
		if err != nil || got.Outcome != DecisionIneligible || got.Reason != ReasonNotEligible {
			t.Fatalf("excluded grantor must not confer delegated eligibility: %+v err=%v", got, err)
		}
		directReq := approvalRequest("p1")
		directReq.Policy.ExcludedRoles = []RoleID{"preparer"}
		if direct, err := DecideApproval(data, nil, directReq); err != nil || direct.Outcome != DecisionIneligible || direct.Reason != ReasonSeparationOfDuties {
			t.Fatalf("direct grantor baseline must be excluded: %+v err=%v", direct, err)
		}
	})

	// AP-12: the applicant is refused even with a delegation to them.
	req := approvalRequest("p2")
	req.Case.Applicant = "p2"
	decision, err = DecideApproval(dataset, active, req)
	if err != nil {
		t.Fatalf("AP-12: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonSelfApproval {
		t.Fatalf("AP-12: got %+v", decision)
	}

	// AP-13: a delegation scoped to another case does not travel.
	wrongCase := delegation
	wrongCase.ID = "del-13"
	wrongCase.CaseScope = "case-9999"
	wrongCaseActive, err := GrantDelegation(nil, grantRequest(wrongCase), testTime)
	if err != nil {
		t.Fatalf("AP-13 setup: %v", err)
	}
	decision, err = DecideApproval(dataset, wrongCaseActive, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-13: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonNotEligible {
		t.Fatalf("AP-13: got %+v", decision)
	}

	// AP-14: a delegation scoped to another tenant does not travel.
	wrongTenant := delegation
	wrongTenant.ID = "del-14"
	wrongTenant.TenantScope = "tenant-b"
	wrongTenantActive, err := GrantDelegation(nil, grantRequest(wrongTenant), testTime)
	if err != nil {
		t.Fatalf("AP-14 setup: %v", err)
	}
	decision, err = DecideApproval(dataset, wrongTenantActive, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-14: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonNotEligible {
		t.Fatalf("AP-14: got %+v", decision)
	}

	// AP-15: amount cap exactly equal is included; above is not.
	equalCap := int64(300000)
	atCap := delegation
	atCap.ID = "del-15a"
	atCap.AmountCapMinor = &equalCap
	atCapActive, err := GrantDelegation(nil, grantRequest(atCap), testTime)
	if err != nil {
		t.Fatalf("AP-15 setup: %v", err)
	}
	decision, err = DecideApproval(dataset, atCapActive, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-15: %v", err)
	}
	if decision.Outcome != DecisionEligible {
		t.Fatalf("AP-15 equal cap: got %+v", decision)
	}
	lowCap := int64(299999)
	overCap := atCap
	overCap.ID = "del-15b"
	overCap.AmountCapMinor = &lowCap
	overCapActive, err := GrantDelegation(nil, grantRequest(overCap), testTime)
	if err != nil {
		t.Fatalf("AP-15b setup: %v", err)
	}
	decision, err = DecideApproval(dataset, overCapActive, approvalRequest("p2"))
	if err != nil {
		t.Fatalf("AP-15b: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonNotEligible {
		t.Fatalf("AP-15b over cap: got %+v", decision)
	}

	// AP-16: two matching grantors are ambiguous, not silently chosen.
	other := Delegation{
		ID: "del-16", Grantor: "p3", Agent: "p2", Role: "approver", Action: "approve",
		CaseScope: "case-1001", TenantScope: "tenant-a",
		From: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
	}
	// p3 is not a current candidate, so make p3 an approver for this test.
	dataset.RoleAssignments = append(dataset.RoleAssignments, RoleAssignment{
		PersonID: "p3", RoleID: "approver", Period: openFrom(testTime),
	})
	both, err := GrantDelegation(active, grantRequest(other), testTime)
	if err != nil {
		t.Fatalf("AP-16 setup: %v", err)
	}
	ambiguousRequest := approvalRequest("p2")
	ambiguousRequest.Case.Applicant = "p4"
	decision, err = DecideApproval(dataset, both, ambiguousRequest)
	if err != nil {
		t.Fatalf("AP-16: %v", err)
	}
	if decision.Outcome != DecisionUndecided || decision.Reason != ReasonDelegationAmbiguous {
		t.Fatalf("AP-16: got %+v", decision)
	}

	// AP-17: a delegation from a non-candidate grantor does not survive.
	onlyP3 := other
	dataset = baseDataset()
	dataset.RoleAssignments = []RoleAssignment{
		{PersonID: "p1", RoleID: "approver", Period: openFrom(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))},
	}
	dataset.Memberships = []Membership{
		{PersonID: "p1", OrgUnitID: "u-sales", Period: period(
			time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))},
		{PersonID: "p2", OrgUnitID: "u-div", Period: openFrom(testTime)},
	}
	policy := basePolicy()
	policy.IncludeResponsibility = false
	req = approvalRequest("p2")
	req.Policy = policy
	survivors, err := GrantDelegation(nil, grantRequest(onlyP3), testTime)
	if err != nil {
		t.Fatalf("AP-17 setup: %v", err)
	}
	decision, err = DecideApproval(dataset, survivors, req)
	if err != nil {
		t.Fatalf("AP-17: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonNotEligible {
		t.Fatalf("AP-17: got %+v", decision)
	}

	// AP-18: a supervisor candidate is eligible with the supervisor basis.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	policy = basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	req = approvalRequest("p1")
	req.Policy = policy
	decision, err = DecideApproval(dataset, nil, req)
	if err != nil {
		t.Fatalf("AP-18: %v", err)
	}
	if decision.Outcome != DecisionEligible || decision.Reason != ReasonSupervisor {
		t.Fatalf("AP-18: got %+v", decision)
	}
	if len(decision.Bases) != 1 || decision.Bases[0] != BasisSupervisor {
		t.Fatalf("AP-18 bases: %+v", decision.Bases)
	}

	// AP-19: a definite self-approval is not hidden by an unresolved
	// candidate set.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	dataset.OrgUnits = []OrgUnit{{ID: "u-sales", SupervisorID: "u-missing"}}
	policy = basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	req = approvalRequest("p1")
	req.Policy = policy
	req.Case.Applicant = "p1"
	decision, err = DecideApproval(dataset, nil, req)
	if err != nil {
		t.Fatalf("AP-19: %v", err)
	}
	if decision.Outcome != DecisionIneligible || decision.Reason != ReasonSelfApproval {
		t.Fatalf("AP-19: got %+v", decision)
	}
	if decision.Candidates.Status != CandidatesUnknown {
		t.Fatalf("AP-19 candidates should still show the unresolved set: %+v", decision.Candidates)
	}
}
