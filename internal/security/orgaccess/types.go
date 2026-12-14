// Package orgaccess composes the existing identity, organization and case
// boundaries into one read-only access decision path.
//
// It does not authenticate users, own an identity ledger, or issue an
// authorization Grant. The inputs are a verified external identity, an
// existing identity link, an existing person link, and the organization
// records an owner already maintains. The outputs are a derived candidate
// set and an approval eligibility outcome. "eligible" means only that this
// decision path permits the actor to be recorded as approver; it is not a
// Grant, an Effect, or a receipt.
package orgaccess

import (
	"fmt"
	"strings"
	"time"
)

type PersonID string
type OrgUnitID string
type RoleID string
type CaseID string
type TenantID string

// Person is the organization model's Person identity. It is not a Host
// principal and not an authentication subject.
type Person struct {
	ID PersonID
}

// OrgUnit is an organization unit. SupervisorID is a structural relation,
// not a read or update grant; walking it derives candidates only.
type OrgUnit struct {
	ID           OrgUnitID
	SupervisorID OrgUnitID
}

// Period is an organization validity period. To zero means open-ended.
type Period struct {
	From time.Time
	To   time.Time
}

// ContainsHalfOpen reports whether t is in [From, To). A zero To means
// open-ended. A zero From never contains a time; callers must configure it.
func (p Period) ContainsHalfOpen(t time.Time) bool {
	if p.From.IsZero() {
		return false
	}
	if t.Before(p.From) {
		return false
	}
	if p.To.IsZero() {
		return true
	}
	return t.Before(p.To)
}

func (p Period) valid() bool {
	return !p.From.IsZero() && (p.To.IsZero() || !p.To.Before(p.From))
}

// Membership is an independently identified affiliation occurrence.
// A person needs at least one active Membership to be an approval candidate;
// the membership is an affiliation gate, not a permission.
type Membership struct {
	PersonID  PersonID
	OrgUnitID OrgUnitID
	Period    Period
}

type Position struct {
	ID        string
	OrgUnitID OrgUnitID
}

type Occupancy struct {
	PersonID   PersonID
	PositionID string
	Period     Period
}

// RoleAssignment is an organizational role assignment. It is not a Host
// Grant, and it does not imply Tenant or write permission.
type RoleAssignment struct {
	PersonID PersonID
	RoleID   RoleID
	Period   Period
}

type Responsibility struct {
	PersonID  PersonID
	OrgUnitID OrgUnitID
	Period    Period
}

// Dataset is the organization view this package reads. It is a value input;
// no function retains or mutates it.
type Dataset struct {
	Persons          []Person
	OrgUnits         []OrgUnit
	Memberships      []Membership
	Positions        []Position
	Occupancies      []Occupancy
	RoleAssignments  []RoleAssignment
	Responsibilities []Responsibility
}

// ApprovalPolicy states which organization facts may produce approval
// candidates. RequiredRole is an organization role, not a Grant.
type ApprovalPolicy struct {
	RequiredRole          RoleID
	IncludeResponsibility bool
	IncludeSupervisor     bool
	ExcludedRoles         []RoleID
}

// Case is the case-specific part of the decision. The field names mirror the
// existing order-assist approval case (oapo.approval_case / oapo.credit_step):
// case_id, quote_digest, applicant, tenant, amount_minor. PolicyVersion is the
// policy revision the case was opened with.
type Case struct {
	ID            CaseID
	QuoteDigest   string
	Applicant     PersonID
	Tenant        TenantID
	AmountMinor   int64
	HandlingUnit  OrgUnitID
	PolicyVersion string
}

func validateCase(c Case) error {
	if strings.TrimSpace(string(c.ID)) == "" {
		return fmt.Errorf("orgaccess: case id is empty")
	}
	if strings.TrimSpace(c.QuoteDigest) == "" {
		return fmt.Errorf("orgaccess: case %s quote digest is empty", c.ID)
	}
	if strings.TrimSpace(string(c.Applicant)) == "" {
		return fmt.Errorf("orgaccess: case %s applicant is empty", c.ID)
	}
	if strings.TrimSpace(string(c.Tenant)) == "" {
		return fmt.Errorf("orgaccess: case %s tenant is empty", c.ID)
	}
	if strings.TrimSpace(string(c.HandlingUnit)) == "" {
		return fmt.Errorf("orgaccess: case %s handling unit is empty", c.ID)
	}
	if strings.TrimSpace(c.PolicyVersion) == "" {
		return fmt.Errorf("orgaccess: case %s policy version is empty", c.ID)
	}
	if c.AmountMinor < 0 {
		return fmt.Errorf("orgaccess: case %s amount is negative", c.ID)
	}
	return nil
}

func (d Dataset) validate() error {
	seenPerson := map[PersonID]bool{}
	for _, p := range d.Persons {
		if strings.TrimSpace(string(p.ID)) == "" {
			return fmt.Errorf("orgaccess: person id is empty")
		}
		seenPerson[p.ID] = true
	}
	seenUnit := map[OrgUnitID]bool{}
	for _, u := range d.OrgUnits {
		if strings.TrimSpace(string(u.ID)) == "" {
			return fmt.Errorf("orgaccess: org unit id is empty")
		}
		if seenUnit[u.ID] {
			return fmt.Errorf("orgaccess: duplicate org unit %s", u.ID)
		}
		seenUnit[u.ID] = true
	}
	seenPosition := map[string]bool{}
	for _, p := range d.Positions {
		if strings.TrimSpace(p.ID) == "" {
			return fmt.Errorf("orgaccess: position id is empty")
		}
		if strings.TrimSpace(string(p.OrgUnitID)) == "" {
			return fmt.Errorf("orgaccess: position %s org unit is empty", p.ID)
		}
		if seenPosition[p.ID] {
			return fmt.Errorf("orgaccess: duplicate position %s", p.ID)
		}
		seenPosition[p.ID] = true
	}
	for i, m := range d.Memberships {
		if strings.TrimSpace(string(m.PersonID)) == "" || strings.TrimSpace(string(m.OrgUnitID)) == "" {
			return fmt.Errorf("orgaccess: membership %d has an empty identifier", i+1)
		}
		if !m.Period.valid() {
			return fmt.Errorf("orgaccess: membership %d has an invalid period", i+1)
		}
	}
	for i, o := range d.Occupancies {
		if strings.TrimSpace(string(o.PersonID)) == "" || strings.TrimSpace(o.PositionID) == "" {
			return fmt.Errorf("orgaccess: occupancy %d has an empty identifier", i+1)
		}
		if !o.Period.valid() {
			return fmt.Errorf("orgaccess: occupancy %d has an invalid period", i+1)
		}
	}
	for i, r := range d.RoleAssignments {
		if strings.TrimSpace(string(r.PersonID)) == "" || strings.TrimSpace(string(r.RoleID)) == "" {
			return fmt.Errorf("orgaccess: role assignment %d has an empty identifier", i+1)
		}
		if !r.Period.valid() {
			return fmt.Errorf("orgaccess: role assignment %d has an invalid period", i+1)
		}
	}
	for i, r := range d.Responsibilities {
		if strings.TrimSpace(string(r.PersonID)) == "" || strings.TrimSpace(string(r.OrgUnitID)) == "" {
			return fmt.Errorf("orgaccess: responsibility %d has an empty identifier", i+1)
		}
		if !r.Period.valid() {
			return fmt.Errorf("orgaccess: responsibility %d has an invalid period", i+1)
		}
	}
	return nil
}
