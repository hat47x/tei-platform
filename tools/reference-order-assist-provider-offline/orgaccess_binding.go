// Org-access binding for the existing order-assist approval case.
//
// This file does not create a second approval engine. It maps the existing
// oapo case/policy/delegation values (principal ids, stage roles, date
// periods) onto the orgaccess person/role Dataset, so the same organization
// access decision can be evaluated for the case-specific model. The mapping
// tables are deployment decisions: a principal is not a Person, and a policy
// role is not an organization role until the deployment says so.
package orderassistoffline

import (
	"fmt"
	"strings"
	"time"

	"tei/internal/security/orgaccess"
)

// ApprovalCaseRecord is the case-specific input this adapter reads. The
// fields mirror oapo.approval_case and oapo.credit_step; it is not a new
// persisted case model.
type ApprovalCaseRecord struct {
	CaseID        string
	QuoteDigest   string
	Applicant     string // oapo principal id
	Tenant        string
	AmountMinor   int64
	PolicyVersion string
	Stage         string
}

// DelegationRecord mirrors the current oapo.delegation columns the adapter
// needs. Revoked rows are kept for history but are not active.
type DelegationRecord struct {
	ID             int64
	Delegator      string // oapo principal id
	Delegate       string // oapo principal id
	Role           string // oapo policy role
	ValidFrom      string // YYYY-MM-DD, closed interval start
	ValidTo        string // YYYY-MM-DD, closed interval end
	AmountCapMinor *int64
	CaseScope      string
	TenantScope    string
	Revoked        bool
}

// ApproverBases optionally widens how one policy role's approval candidates are
// derived. The zero value keeps the organization-role basis only, so a
// deployment that says nothing keeps the behaviour it had before this option
// existed. These flags widen *candidate derivation* only: they never grant
// authority, and the existing runtime checks still run.
type ApproverBases struct {
	// Responsibility admits a person who holds an active Responsibility for the
	// case's handling unit.
	Responsibility bool
	// Supervisor admits the supervisor chain above the case's handling unit.
	Supervisor bool
}

// OrgAccessBinding is the deployment's mapping from the case model to the
// organization model. Missing mappings are configuration errors, not denials.
type OrgAccessBinding struct {
	PersonByPrincipal   map[string]orgaccess.PersonID
	OrgRoleByPolicyRole map[string]orgaccess.RoleID
	HandlingUnitByCase  map[string]orgaccess.OrgUnitID
	// ApproverBasesByPolicyRole optionally adds responsibility and supervisor
	// candidate bases per policy role. An absent entry means role-only.
	ApproverBasesByPolicyRole map[string]ApproverBases
}

func (b OrgAccessBinding) person(principal, field string) (orgaccess.PersonID, error) {
	if strings.TrimSpace(principal) == "" {
		return "", fmt.Errorf("org-access binding: %s is empty", field)
	}
	person, ok := b.PersonByPrincipal[principal]
	if !ok || strings.TrimSpace(string(person)) == "" {
		return "", fmt.Errorf("org-access binding: %s principal %q has no person mapping", field, principal)
	}
	return person, nil
}

func (b OrgAccessBinding) role(policyRole, field string) (orgaccess.RoleID, error) {
	if strings.TrimSpace(policyRole) == "" {
		return "", fmt.Errorf("org-access binding: %s policy role is empty", field)
	}
	role, ok := b.OrgRoleByPolicyRole[policyRole]
	if !ok || strings.TrimSpace(string(role)) == "" {
		return "", fmt.Errorf("org-access binding: %s policy role %q has no organization role mapping", field, policyRole)
	}
	return role, nil
}

func (b OrgAccessBinding) handlingUnit(caseID string) (orgaccess.OrgUnitID, error) {
	unit, ok := b.HandlingUnitByCase[caseID]
	if !ok || strings.TrimSpace(string(unit)) == "" {
		return "", fmt.Errorf("org-access binding: case %q has no handling-unit mapping", caseID)
	}
	return unit, nil
}

func stage(policy Policy, stageID string) (Stage, error) {
	for _, candidate := range policy.Stages {
		if candidate.ID == stageID {
			return candidate, nil
		}
	}
	return Stage{}, fmt.Errorf("org-access binding: policy %q has no stage %q", policy.Version, stageID)
}

// Case maps one oapo case and its current policy stage to orgaccess.
func (b OrgAccessBinding) Case(record ApprovalCaseRecord, policy Policy) (orgaccess.Case, orgaccess.ApprovalPolicy, error) {
	if err := policy.Validate(); err != nil {
		return orgaccess.Case{}, orgaccess.ApprovalPolicy{}, err
	}
	current, err := stage(policy, record.Stage)
	if err != nil {
		return orgaccess.Case{}, orgaccess.ApprovalPolicy{}, err
	}
	requiredRole, err := b.role(current.Role, "stage "+current.ID)
	if err != nil {
		return orgaccess.Case{}, orgaccess.ApprovalPolicy{}, err
	}
	applicant, err := b.person(record.Applicant, "case applicant")
	if err != nil {
		return orgaccess.Case{}, orgaccess.ApprovalPolicy{}, err
	}
	unit, err := b.handlingUnit(record.CaseID)
	if err != nil {
		return orgaccess.Case{}, orgaccess.ApprovalPolicy{}, err
	}
	approvalPolicy := orgaccess.ApprovalPolicy{RequiredRole: requiredRole}
	// The deployment may widen candidate derivation for this policy role. An
	// absent entry keeps role-only selection, so this option never changes a
	// deployment that does not opt in.
	if bases, ok := b.ApproverBasesByPolicyRole[current.Role]; ok {
		approvalPolicy.IncludeResponsibility = bases.Responsibility
		approvalPolicy.IncludeSupervisor = bases.Supervisor
	}
	return orgaccess.Case{
		ID:            orgaccess.CaseID(record.CaseID),
		QuoteDigest:   record.QuoteDigest,
		Applicant:     applicant,
		Tenant:        orgaccess.TenantID(record.Tenant),
		AmountMinor:   record.AmountMinor,
		HandlingUnit:  unit,
		PolicyVersion: record.PolicyVersion,
	}, approvalPolicy, nil
}

// Delegations maps the oapo delegation rows to orgaccess. A row whose
// principal or role is not mapped is a configuration error; it is not skipped,
// because skipping would silently widen or narrow the delegation set.
func (b OrgAccessBinding) Delegations(records []DelegationRecord) ([]orgaccess.Delegation, error) {
	result := make([]orgaccess.Delegation, 0, len(records))
	for i, record := range records {
		grantor, err := b.person(record.Delegator, fmt.Sprintf("delegation %d delegator", i+1))
		if err != nil {
			return nil, err
		}
		agent, err := b.person(record.Delegate, fmt.Sprintf("delegation %d delegate", i+1))
		if err != nil {
			return nil, err
		}
		role, err := b.role(record.Role, fmt.Sprintf("delegation %d role", i+1))
		if err != nil {
			return nil, err
		}
		from, err := time.Parse("2006-01-02", record.ValidFrom)
		if err != nil {
			return nil, fmt.Errorf("org-access binding: delegation %d valid_from: %w", i+1, err)
		}
		to, err := time.Parse("2006-01-02", record.ValidTo)
		if err != nil {
			return nil, fmt.Errorf("org-access binding: delegation %d valid_to: %w", i+1, err)
		}
		if to.Before(from) {
			return nil, fmt.Errorf("org-access binding: delegation %d valid_to is before valid_from", i+1)
		}
		result = append(result, orgaccess.Delegation{
			ID:             fmt.Sprintf("%d", record.ID),
			Grantor:        grantor,
			Agent:          agent,
			Role:           role,
			Action:         "approve",
			CaseScope:      orgaccess.CaseID(record.CaseScope),
			TenantScope:    orgaccess.TenantID(record.TenantScope),
			From:           from,
			To:             to.Add(24*time.Hour - time.Nanosecond),
			AmountCapMinor: record.AmountCapMinor,
			Revoked:        record.Revoked,
		})
	}
	return result, nil
}
