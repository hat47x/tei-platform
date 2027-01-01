package orderassistoffline

import (
	"path/filepath"
	"testing"
	"time"

	"tei/internal/security/orgaccess"
)

func bindingDataset() orgaccess.Dataset {
	from := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	return orgaccess.Dataset{
		Persons:  []orgaccess.Person{{ID: "person-01"}, {ID: "person-02"}, {ID: "person-03"}},
		OrgUnits: []orgaccess.OrgUnit{{ID: "unit-sales"}},
		Memberships: []orgaccess.Membership{
			{PersonID: "person-01", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
			{PersonID: "person-02", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
			{PersonID: "person-03", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
		},
		RoleAssignments: []orgaccess.RoleAssignment{
			{PersonID: "person-01", RoleID: "approver", Period: orgaccess.Period{From: from}},
			{PersonID: "person-03", RoleID: "preparer", Period: orgaccess.Period{From: from}},
		},
	}
}

func TestOrgAccessBindingMapsTheExistingApprovalModel(t *testing.T) {
	policy, err := LoadPolicy(filepath.Join("testdata", "approval-policy-v1.json"))
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	binding := OrgAccessBinding{
		PersonByPrincipal: map[string]orgaccess.PersonID{
			"principal-manager":   "person-01",
			"principal-delegate":  "person-02",
			"principal-applicant": "person-03",
		},
		OrgRoleByPolicyRole: map[string]orgaccess.RoleID{
			"manager":    "approver",
			"sales-head": "approver",
			"director":   "approver",
		},
		HandlingUnitByCase: map[string]orgaccess.OrgUnitID{
			"case-1001": "unit-sales",
		},
	}
	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	record := ApprovalCaseRecord{
		CaseID: "case-1001", QuoteDigest: "sha256:1001", Applicant: "principal-applicant",
		Tenant: "tenant-a", AmountMinor: 300000, PolicyVersion: policy.Version, Stage: "S1-manager",
	}
	approvalCase, approvalPolicy, err := binding.Case(record, policy)
	if err != nil {
		t.Fatalf("case binding: %v", err)
	}
	if approvalCase.Applicant != "person-03" || approvalCase.HandlingUnit != "unit-sales" ||
		approvalCase.PolicyVersion != "discount-approval/v1" || approvalPolicy.RequiredRole != "approver" {
		t.Fatalf("unexpected case binding: %+v %+v", approvalCase, approvalPolicy)
	}

	delegationRecords := []DelegationRecord{{
		ID: 1, Delegator: "principal-manager", Delegate: "principal-delegate", Role: "manager",
		ValidFrom: "2026-12-10", ValidTo: "2026-12-20", AmountCapMinor: int64Pointer(300000),
		CaseScope: "case-1001", TenantScope: "tenant-a",
	}}
	delegations, err := binding.Delegations(delegationRecords)
	if err != nil {
		t.Fatalf("delegation binding: %v", err)
	}
	if len(delegations) != 1 || delegations[0].Grantor != "person-01" || delegations[0].Agent != "person-02" ||
		delegations[0].Role != "approver" || delegations[0].ID != "1" {
		t.Fatalf("unexpected delegation binding: %+v", delegations)
	}

	for _, test := range []struct {
		name    string
		actor   orgaccess.PersonID
		outcome orgaccess.DecisionOutcome
		reason  string
	}{
		{"role", "person-01", orgaccess.DecisionEligible, orgaccess.ReasonRole},
		{"delegation", "person-02", orgaccess.DecisionEligible, orgaccess.ReasonDelegation},
		{"self approval", "person-03", orgaccess.DecisionIneligible, orgaccess.ReasonSelfApproval},
	} {
		t.Run(test.name, func(t *testing.T) {
			decision, err := orgaccess.DecideApproval(bindingDataset(), delegations, orgaccess.ApprovalRequest{
				Case: approvalCase, Actor: test.actor, Action: "approve",
				ExpectedQuoteDigest: approvalCase.QuoteDigest, Policy: approvalPolicy, AsOf: asOf,
			})
			if err != nil {
				t.Fatalf("decide: %v", err)
			}
			if decision.Outcome != test.outcome || decision.Reason != test.reason {
				t.Fatalf("decision: %+v", decision)
			}
			if test.reason == orgaccess.ReasonDelegation &&
				(decision.DelegationID != "1" || decision.OnBehalfOf != "person-01") {
				t.Fatalf("delegation metadata: %+v", decision)
			}
		})
	}

	// A missing mapping is a deployment error, not a denial.
	broken := binding
	broken.HandlingUnitByCase = map[string]orgaccess.OrgUnitID{}
	if _, _, err := broken.Case(record, policy); err == nil {
		t.Fatal("expected an unmapped handling-unit error")
	}
	if _, err := broken.Delegations(delegationRecords); err != nil {
		t.Fatalf("delegation should not depend on a handling unit: %v", err)
	}
	brokenRoles := binding
	brokenRoles.OrgRoleByPolicyRole = map[string]orgaccess.RoleID{}
	if _, _, err := brokenRoles.Case(record, policy); err == nil {
		t.Fatal("expected an unmapped role error")
	}
	brokenPrincipals := binding
	brokenPrincipals.PersonByPrincipal = map[string]orgaccess.PersonID{}
	if _, _, err := brokenPrincipals.Case(record, policy); err == nil {
		t.Fatal("expected an unmapped applicant error")
	}
	if _, err := brokenPrincipals.Delegations(delegationRecords); err == nil {
		t.Fatal("expected an unmapped delegation principal error")
	}
}

func int64Pointer(value int64) *int64 { return &value }

// TestOrgAccessBindingForwardsOptionalApproverBases proves the adapter forwards
// the deployment's responsibility/supervisor decision to orgaccess, and that an
// undeclared deployment keeps role-only candidate selection. The expected
// outcomes are the orgaccess rules, not the adapter's own invention: the
// adapter only chooses which bases the policy may use.
func TestOrgAccessBindingForwardsOptionalApproverBases(t *testing.T) {
	policy, err := LoadPolicy(filepath.Join("testdata", "approval-policy-v1.json"))
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	from := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	// person-01 holds the approver role. person-02 holds only a Responsibility
	// for the handling unit. person-04 occupies a position inside the handling
	// unit, which is what the supervisor basis admits. person-03 is the
	// applicant and must never become a candidate.
	dataset := orgaccess.Dataset{
		Persons: []orgaccess.Person{{ID: "person-01"}, {ID: "person-02"}, {ID: "person-03"}, {ID: "person-04"}},
		OrgUnits: []orgaccess.OrgUnit{
			{ID: "unit-sales"},
		},
		Memberships: []orgaccess.Membership{
			{PersonID: "person-01", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
			{PersonID: "person-02", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
			{PersonID: "person-04", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
		},
		Positions: []orgaccess.Position{{ID: "pos-supervisor", OrgUnitID: "unit-sales"}},
		Occupancies: []orgaccess.Occupancy{
			{PersonID: "person-04", PositionID: "pos-supervisor", Period: orgaccess.Period{From: from}},
		},
		RoleAssignments: []orgaccess.RoleAssignment{
			{PersonID: "person-01", RoleID: "approver", Period: orgaccess.Period{From: from}},
		},
		Responsibilities: []orgaccess.Responsibility{
			{PersonID: "person-02", OrgUnitID: "unit-sales", Period: orgaccess.Period{From: from}},
		},
	}

	record := ApprovalCaseRecord{
		CaseID: "case-1001", QuoteDigest: "sha256:1001", Applicant: "principal-applicant",
		Tenant: "tenant-a", AmountMinor: 300000, PolicyVersion: policy.Version, Stage: "S1-manager",
	}
	base := OrgAccessBinding{
		PersonByPrincipal: map[string]orgaccess.PersonID{
			"principal-manager":        "person-01",
			"principal-responsibility": "person-02",
			"principal-supervisor":     "person-04",
			"principal-applicant":      "person-03",
		},
		OrgRoleByPolicyRole: map[string]orgaccess.RoleID{
			"manager": "approver",
		},
		HandlingUnitByCase: map[string]orgaccess.OrgUnitID{
			"case-1001": "unit-sales",
		},
	}
	decide := func(t *testing.T, binding OrgAccessBinding, principal string) orgaccess.Decision {
		t.Helper()
		person, ok := binding.PersonByPrincipal[principal]
		if !ok {
			t.Fatalf("principal %q is not mapped", principal)
		}
		approvalCase, approvalPolicy, err := binding.Case(record, policy)
		if err != nil {
			t.Fatalf("case binding: %v", err)
		}
		decision, err := orgaccess.DecideApproval(dataset, nil, orgaccess.ApprovalRequest{
			Case: approvalCase, Actor: person, Action: "approve",
			ExpectedQuoteDigest: approvalCase.QuoteDigest, Policy: approvalPolicy, AsOf: asOf,
		})
		if err != nil {
			t.Fatalf("decide: %v", err)
		}
		return decision
	}

	// 1. A deployment that declares nothing keeps role-only selection.
	if _, approvalPolicy, err := base.Case(record, policy); err != nil {
		t.Fatalf("case binding: %v", err)
	} else if approvalPolicy.IncludeResponsibility || approvalPolicy.IncludeSupervisor {
		t.Fatalf("undeclared deployment widened the bases: %+v", approvalPolicy)
	}
	if got := decide(t, base, "principal-responsibility"); got.Outcome != orgaccess.DecisionIneligible || got.Reason != orgaccess.ReasonNotEligible {
		t.Fatalf("role-only deployment admitted a responsibility-only candidate: %+v", got)
	}
	if got := decide(t, base, "principal-supervisor"); got.Outcome != orgaccess.DecisionIneligible || got.Reason != orgaccess.ReasonNotEligible {
		t.Fatalf("role-only deployment admitted a supervisor-only candidate: %+v", got)
	}
	if got := decide(t, base, "principal-manager"); got.Outcome != orgaccess.DecisionEligible || got.Reason != orgaccess.ReasonRole {
		t.Fatalf("role candidate should stay eligible: %+v", got)
	}

	// 2. Declaring responsibility forwards it; the basis comes from orgaccess.
	withResponsibility := base
	withResponsibility.ApproverBasesByPolicyRole = map[string]ApproverBases{
		"manager": {Responsibility: true},
	}
	if _, approvalPolicy, err := withResponsibility.Case(record, policy); err != nil {
		t.Fatalf("case binding: %v", err)
	} else if !approvalPolicy.IncludeResponsibility || approvalPolicy.IncludeSupervisor {
		t.Fatalf("responsibility declaration was not forwarded exactly: %+v", approvalPolicy)
	}
	if got := decide(t, withResponsibility, "principal-responsibility"); got.Outcome != orgaccess.DecisionEligible || got.Reason != orgaccess.ReasonResponsibility {
		t.Fatalf("responsibility basis was not applied: %+v", got)
	}

	// 3. Declaring supervisor forwards it, independently of responsibility.
	withSupervisor := base
	withSupervisor.ApproverBasesByPolicyRole = map[string]ApproverBases{
		"manager": {Supervisor: true},
	}
	if _, approvalPolicy, err := withSupervisor.Case(record, policy); err != nil {
		t.Fatalf("case binding: %v", err)
	} else if approvalPolicy.IncludeResponsibility || !approvalPolicy.IncludeSupervisor {
		t.Fatalf("supervisor declaration was not forwarded exactly: %+v", approvalPolicy)
	}
	if got := decide(t, withSupervisor, "principal-supervisor"); got.Outcome != orgaccess.DecisionEligible || got.Reason != orgaccess.ReasonSupervisor {
		t.Fatalf("supervisor basis was not applied: %+v", got)
	}
	// The supervisor declaration must not admit the responsibility-only person.
	if got := decide(t, withSupervisor, "principal-responsibility"); got.Outcome != orgaccess.DecisionIneligible || got.Reason != orgaccess.ReasonNotEligible {
		t.Fatalf("supervisor-only declaration admitted an unrelated basis: %+v", got)
	}
}
