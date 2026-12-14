package orgaccess

import (
	"testing"
	"time"
)

var testTime = time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

func period(from, to time.Time) Period { return Period{From: from, To: to} }

func openFrom(from time.Time) Period { return Period{From: from} }

func baseDataset() Dataset {
	return Dataset{
		Persons: []Person{{ID: "p1"}, {ID: "p2"}, {ID: "p3"}, {ID: "p4"}},
		OrgUnits: []OrgUnit{
			{ID: "u-sales", SupervisorID: "u-div"},
			{ID: "u-div"},
		},
		Positions: []Position{
			{ID: "pos-mgr", OrgUnitID: "u-sales"},
			{ID: "pos-divhead", OrgUnitID: "u-div"},
		},
		Memberships: []Membership{
			{PersonID: "p1", OrgUnitID: "u-sales", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
			{PersonID: "p2", OrgUnitID: "u-div", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
			{PersonID: "p3", OrgUnitID: "u-sales", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
			{PersonID: "p4", OrgUnitID: "u-sales", Period: period(
				time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))},
		},
		Occupancies: []Occupancy{
			{PersonID: "p1", PositionID: "pos-mgr", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
			{PersonID: "p2", PositionID: "pos-divhead", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
		},
		RoleAssignments: []RoleAssignment{
			{PersonID: "p1", RoleID: "approver", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
			{PersonID: "p3", RoleID: "preparer", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
		},
		Responsibilities: []Responsibility{
			{PersonID: "p3", OrgUnitID: "u-sales", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC))},
		},
	}
}

func baseCase() Case {
	return Case{
		ID:            "case-1001",
		QuoteDigest:   "sha256:1001",
		Applicant:     "p3",
		Tenant:        "tenant-a",
		AmountMinor:   300000,
		HandlingUnit:  "u-sales",
		PolicyVersion: "v1",
	}
}

func basePolicy() ApprovalPolicy {
	return ApprovalPolicy{RequiredRole: "approver", IncludeResponsibility: true, IncludeSupervisor: false}
}

func findCandidate(t *testing.T, set CandidateSet, person PersonID) Candidate {
	t.Helper()
	for _, candidate := range set.Candidates {
		if candidate.PersonID == person {
			return candidate
		}
	}
	t.Fatalf("candidate %s not found in %+v", person, set)
	return Candidate{}
}

func hasBasis(c Candidate, basis CandidateBasis) bool {
	for _, b := range c.Bases {
		if b == basis {
			return true
		}
	}
	return false
}

func TestResolveCandidatesStatuses(t *testing.T) {
	dataset := baseDataset()
	policy := basePolicy()

	// AO-01: no role assignment -> nobody.
	noRolePolicy := policy
	noRolePolicy.RequiredRole = "missing-role"
	noRolePolicy.IncludeResponsibility = false
	noRolePolicy.IncludeSupervisor = false
	set, err := ResolveCandidates(dataset, baseCase(), noRolePolicy, testTime)
	if err != nil {
		t.Fatalf("AO-01: %v", err)
	}
	if set.Status != CandidatesNone || len(set.Candidates) != 0 {
		t.Fatalf("AO-01: got %+v", set)
	}

	// AO-02: one approver -> resolved.
	policy02 := policy
	policy02.IncludeResponsibility = false
	set, err = ResolveCandidates(dataset, baseCase(), policy02, testTime)
	if err != nil {
		t.Fatalf("AO-02: %v", err)
	}
	if set.Status != CandidatesResolved || len(set.Candidates) != 1 {
		t.Fatalf("AO-02: got %+v", set)
	}
	candidate := findCandidate(t, set, "p1")
	if !hasBasis(candidate, BasisRole) {
		t.Fatalf("AO-02: %+v", candidate)
	}

	// AO-03: two approvers -> multiple, deterministic order.
	dataset.RoleAssignments = append(dataset.RoleAssignments, RoleAssignment{
		PersonID: "p2", RoleID: "approver", Period: openFrom(time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)),
	})
	set, err = ResolveCandidates(dataset, baseCase(), policy02, testTime)
	if err != nil {
		t.Fatalf("AO-03: %v", err)
	}
	if set.Status != CandidatesMultiple || len(set.Candidates) != 2 {
		t.Fatalf("AO-03: got %+v", set)
	}
	if set.Candidates[0].PersonID != "p1" || set.Candidates[1].PersonID != "p2" {
		t.Fatalf("AO-03: not ordered: %+v", set.Candidates)
	}

	// AO-04: responsibility only.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	policy4 := policy
	policy4.IncludeResponsibility = true
	policy4.IncludeSupervisor = false
	set, err = ResolveCandidates(dataset, baseCase(), policy4, testTime)
	if err != nil {
		t.Fatalf("AO-04: %v", err)
	}
	if set.Status != CandidatesResolved || set.Candidates[0].PersonID != "p3" {
		t.Fatalf("AO-04: got %+v", set)
	}
	if !hasBasis(set.Candidates[0], BasisResponsibility) {
		t.Fatalf("AO-04: %+v", set.Candidates[0])
	}

	// AO-05: supervisor at the handling unit itself.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	policy5 := policy
	policy5.IncludeResponsibility = false
	policy5.IncludeSupervisor = true
	set, err = ResolveCandidates(dataset, baseCase(), policy5, testTime)
	if err != nil {
		t.Fatalf("AO-05: %v", err)
	}
	if set.Status != CandidatesMultiple {
		t.Fatalf("AO-05: got %+v", set)
	}
	if !hasBasis(findCandidate(t, set, "p1"), BasisSupervisor) || !hasBasis(findCandidate(t, set, "p2"), BasisSupervisor) {
		t.Fatalf("AO-05: %+v", set.Candidates)
	}

	// AO-06: membership To exactly equals asOf -> not active (half-open).
	dataset = baseDataset()
	dataset.Memberships = []Membership{{PersonID: "p1", OrgUnitID: "u-sales", Period: period(
		time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC), testTime)}}
	set, err = ResolveCandidates(dataset, baseCase(), policy, testTime)
	if err != nil {
		t.Fatalf("AO-06: %v", err)
	}
	if set.Status != CandidatesNone || len(set.Candidates) != 0 {
		t.Fatalf("AO-06: got %+v", set)
	}

	// AO-07: membership From exactly equals asOf -> active.
	dataset = baseDataset()
	dataset.Memberships = []Membership{{PersonID: "p1", OrgUnitID: "u-sales", Period: openFrom(testTime)}}
	set, err = ResolveCandidates(dataset, baseCase(), policy, testTime)
	if err != nil {
		t.Fatalf("AO-07: %v", err)
	}
	if set.Status != CandidatesResolved || set.Candidates[0].PersonID != "p1" {
		t.Fatalf("AO-07: got %+v", set)
	}
}

func TestResolveCandidatesIncompleteSources(t *testing.T) {
	// AO-08: duplicate person -> unknown, not silently deduped.
	dataset := baseDataset()
	dataset.Persons = append(dataset.Persons, Person{ID: "p1"})
	set, err := ResolveCandidates(dataset, baseCase(), basePolicy(), testTime)
	if err != nil {
		t.Fatalf("AO-08: %v", err)
	}
	if set.Status != CandidatesUnknown {
		t.Fatalf("AO-08: got %+v", set)
	}
	if !containsReason(set.Reasons, "duplicate_person") {
		t.Fatalf("AO-08: reasons %+v", set.Reasons)
	}

	// AO-09: role assignment for an unknown person -> unknown.
	dataset = baseDataset()
	dataset.RoleAssignments = []RoleAssignment{{PersonID: "p9", RoleID: "approver", Period: openFrom(testTime)}}
	set, err = ResolveCandidates(dataset, baseCase(), basePolicy(), testTime)
	if err != nil {
		t.Fatalf("AO-09: %v", err)
	}
	if set.Status != CandidatesUnknown || !containsReason(set.Reasons, "unknown_person") {
		t.Fatalf("AO-09: got %+v", set)
	}

	// AO-10: missing supervisor unit -> unknown with partial candidates.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	dataset.OrgUnits = []OrgUnit{{ID: "u-sales", SupervisorID: "u-missing"}}
	policy := basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	set, err = ResolveCandidates(dataset, baseCase(), policy, testTime)
	if err != nil {
		t.Fatalf("AO-10: %v", err)
	}
	if set.Status != CandidatesUnknown || !containsReason(set.Reasons, "supervisor_unit_missing") {
		t.Fatalf("AO-10: got %+v", set)
	}

	// AO-11: supervisor cycle -> cycle, reasons include supervisor_cycle.
	dataset = baseDataset()
	dataset.RoleAssignments = nil
	dataset.Responsibilities = nil
	dataset.OrgUnits = []OrgUnit{
		{ID: "u-sales", SupervisorID: "u-div"},
		{ID: "u-div", SupervisorID: "u-sales"},
	}
	policy = basePolicy()
	policy.IncludeResponsibility = false
	policy.IncludeSupervisor = true
	set, err = ResolveCandidates(dataset, baseCase(), policy, testTime)
	if err != nil {
		t.Fatalf("AO-11: %v", err)
	}
	if set.Status != CandidatesCycle || !containsReason(set.Reasons, "supervisor_cycle") {
		t.Fatalf("AO-11: got %+v", set)
	}

	// AO-12: malformed period -> error, not a silent unknown.
	dataset = baseDataset()
	dataset.Memberships = []Membership{{PersonID: "p1", OrgUnitID: "u-sales", Period: period(testTime, testTime.Add(-time.Hour))}}
	if _, err := ResolveCandidates(dataset, baseCase(), basePolicy(), testTime); err == nil {
		t.Fatal("AO-12: expected an error for a reversed period")
	}

	// AO-13: active role assignment but only expired membership -> not a candidate.
	dataset = baseDataset()
	dataset.Memberships = []Membership{{PersonID: "p1", OrgUnitID: "u-sales", Period: period(
		time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))}}
	dataset.RoleAssignments = []RoleAssignment{{PersonID: "p1", RoleID: "approver", Period: openFrom(testTime)}}
	set, err = ResolveCandidates(dataset, baseCase(), basePolicy(), testTime)
	if err != nil {
		t.Fatalf("AO-13: %v", err)
	}
	if set.Status != CandidatesNone || len(set.Candidates) != 0 {
		t.Fatalf("AO-13: got %+v", set)
	}

	// AO-14: empty required role -> configuration error.
	if _, err := ResolveCandidates(baseDataset(), baseCase(), ApprovalPolicy{}, testTime); err == nil {
		t.Fatal("AO-14: expected an error for an empty required role")
	}
}
