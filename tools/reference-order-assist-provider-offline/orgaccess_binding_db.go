// Real-table binding for the existing order-assist approval case.
//
// The SQL in this file reads the case-specific tables the order-assist
// reference already owns (oapo.approval_case / oapo.credit_step /
// oapo.policy / oapo.delegation). It does not create those tables and does
// not replace their owner. The deployment's principal->Person,
// policy-role->organization-role, and case->HandlingUnit mappings live in a
// separate fixed schema because none of those identities are equal by name.
package orderassistoffline

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess"
)

var mappingIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// CaseDatabase reads the order-assist case tables and the deployment's
// mapping tables. It is read-only.
type CaseDatabase struct {
	Pool          *pgxpool.Pool
	MappingSchema string
}

// NewCaseDatabase validates the fixed mapping schema. It applies no DDL.
func NewCaseDatabase(pool *pgxpool.Pool, mappingSchema string) (CaseDatabase, error) {
	if pool == nil {
		return CaseDatabase{}, fmt.Errorf("case database needs a pool")
	}
	if !mappingIdentifier.MatchString(mappingSchema) {
		return CaseDatabase{}, fmt.Errorf("case database needs a valid mapping schema identifier")
	}
	return CaseDatabase{Pool: pool, MappingSchema: mappingSchema}, nil
}

// MappingSQL is the reference layout for the deployment mapping tables. It
// applies nothing by itself; a deployment that already created these tables
// runs the returned statements once to bring them to this layout. The two
// ALTERs are what make an older policy_role table readable: without them the
// bases columns are absent and LoadBinding refuses by name.
func (d CaseDatabase) MappingSQL() []string {
	quoted := `"` + d.MappingSchema + `"`
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + quoted + `.person_principal (
			principal_id text PRIMARY KEY,
			person_id text NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS ` + quoted + `.policy_role (
			policy_role text PRIMARY KEY,
			org_role text NOT NULL,
			include_responsibility boolean NOT NULL DEFAULT false,
			include_supervisor boolean NOT NULL DEFAULT false
		)`,
		`ALTER TABLE ` + quoted + `.policy_role ADD COLUMN IF NOT EXISTS include_responsibility boolean NOT NULL DEFAULT false`,
		`ALTER TABLE ` + quoted + `.policy_role ADD COLUMN IF NOT EXISTS include_supervisor boolean NOT NULL DEFAULT false`,
		`CREATE TABLE IF NOT EXISTS ` + quoted + `.case_handling_unit (
			case_id text PRIMARY KEY,
			org_unit_id text NOT NULL
		)`,
	}
}

// LoadBinding reads the deployment mappings. An empty mapping table is an
// empty binding; the later Case/Delegations calls report the missing value as
// a configuration error.
func (d CaseDatabase) LoadBinding(ctx context.Context) (OrgAccessBinding, error) {
	if ctx == nil || d.Pool == nil || !mappingIdentifier.MatchString(d.MappingSchema) {
		return OrgAccessBinding{}, fmt.Errorf("case database is not configured")
	}
	binding := OrgAccessBinding{
		PersonByPrincipal:         map[string]orgaccess.PersonID{},
		OrgRoleByPolicyRole:       map[string]orgaccess.RoleID{},
		HandlingUnitByCase:        map[string]orgaccess.OrgUnitID{},
		ApproverBasesByPolicyRole: map[string]ApproverBases{},
	}
	if err := d.loadPersonPrincipals(ctx, &binding); err != nil {
		return OrgAccessBinding{}, err
	}
	if err := d.loadPolicyRoles(ctx, &binding); err != nil {
		return OrgAccessBinding{}, err
	}
	if err := d.loadCaseHandlingUnits(ctx, &binding); err != nil {
		return OrgAccessBinding{}, err
	}
	return binding, nil
}

func (d CaseDatabase) loadPersonPrincipals(ctx context.Context, binding *OrgAccessBinding) error {
	rows, err := d.Pool.Query(ctx, `SELECT principal_id, person_id FROM "`+d.MappingSchema+`".person_principal ORDER BY principal_id`)
	if err != nil {
		return fmt.Errorf("read person-principal mapping: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var principal, person string
		if err := rows.Scan(&principal, &person); err != nil {
			return fmt.Errorf("scan person-principal mapping: %w", err)
		}
		binding.PersonByPrincipal[principal] = orgaccess.PersonID(person)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read person-principal mapping: %w", err)
	}
	return nil
}

// policyRoleBasesColumns are the optional bases columns of policy_role. A
// deployment whose table predates the bases has neither, and reads the same
// mapping with role-only candidate selection.
var policyRoleBasesColumns = []string{"include_responsibility", "include_supervisor"}

// availablePolicyRoleColumns reports which optional bases columns this
// deployment's policy_role table actually has. It reads the catalog, not a
// guessed schema, so a table with only one of the two columns still reads.
func (d CaseDatabase) availablePolicyRoleColumns(ctx context.Context) (map[string]bool, error) {
	rows, err := d.Pool.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema=$1 AND table_name='policy_role'`, d.MappingSchema)
	if err != nil {
		return nil, fmt.Errorf("read policy-role columns: %w", err)
	}
	defer rows.Close()
	present := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan policy-role columns: %w", err)
		}
		present[name] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read policy-role columns: %w", err)
	}
	return present, nil
}

func (d CaseDatabase) loadPolicyRoles(ctx context.Context, binding *OrgAccessBinding) error {
	present, err := d.availablePolicyRoleColumns(ctx)
	if err != nil {
		return err
	}
	// The bases columns are required, not optional. A table that predates
	// them is refused by name rather than read a second way: a silent
	// "legacy mode" would be a second schema to keep correct, and the
	// deployment would run on role-only selection without anyone saying so.
	var missing []string
	for _, column := range policyRoleBasesColumns {
		if !present[column] {
			missing = append(missing, column)
		}
	}
	if len(missing) > 0 {
		alters := make([]string, 0, len(missing))
		for _, column := range missing {
			alters = append(alters, "ALTER TABLE "+d.MappingSchema+".policy_role ADD COLUMN IF NOT EXISTS "+column+" boolean NOT NULL DEFAULT false")
		}
		return fmt.Errorf("read policy-role mapping: the policy_role table in schema %s has no column(s) %s; apply the ALTER statements this package's MappingSQL returns (%s) before reading the bases",
			d.MappingSchema, strings.Join(missing, ", "), strings.Join(alters, "; "))
	}
	rows, err := d.Pool.Query(ctx, `SELECT policy_role, org_role, include_responsibility, include_supervisor FROM "`+d.MappingSchema+`".policy_role ORDER BY policy_role`)
	if err != nil {
		return fmt.Errorf("read policy-role mapping: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var policyRole, orgRole string
		var includeResponsibility, includeSupervisor bool
		if err := rows.Scan(&policyRole, &orgRole, &includeResponsibility, &includeSupervisor); err != nil {
			return fmt.Errorf("scan policy-role mapping: %w", err)
		}
		binding.OrgRoleByPolicyRole[policyRole] = orgaccess.RoleID(orgRole)
		if includeResponsibility || includeSupervisor {
			binding.ApproverBasesByPolicyRole[policyRole] = ApproverBases{
				Responsibility: includeResponsibility,
				Supervisor:     includeSupervisor,
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read policy-role mapping: %w", err)
	}
	return nil
}

func (d CaseDatabase) loadCaseHandlingUnits(ctx context.Context, binding *OrgAccessBinding) error {
	rows, err := d.Pool.Query(ctx, `SELECT case_id, org_unit_id FROM "`+d.MappingSchema+`".case_handling_unit ORDER BY case_id`)
	if err != nil {
		return fmt.Errorf("read case-handling-unit mapping: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var caseID, unitID string
		if err := rows.Scan(&caseID, &unitID); err != nil {
			return fmt.Errorf("scan case-handling-unit mapping: %w", err)
		}
		binding.HandlingUnitByCase[caseID] = orgaccess.OrgUnitID(unitID)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read case-handling-unit mapping: %w", err)
	}
	return nil
}

// LoadCase reads one approval case, its pinned policy and the current
// delegation rows from the existing oapo tables. A case with no credit step
// has amount 0; a missing case is an error.
func (d CaseDatabase) LoadCase(ctx context.Context, caseID string) (ApprovalCaseRecord, Policy, []DelegationRecord, error) {
	if ctx == nil || d.Pool == nil {
		return ApprovalCaseRecord{}, Policy{}, nil, fmt.Errorf("case database is not configured")
	}
	if strings.TrimSpace(caseID) == "" {
		return ApprovalCaseRecord{}, Policy{}, nil, fmt.Errorf("case id is empty")
	}
	var record ApprovalCaseRecord
	err := d.Pool.QueryRow(ctx, `
		SELECT c.case_id, c.quote_digest, COALESCE(c.applicant, ''), c.tenant,
		       c.policy_version, COALESCE(c.stage, ''),
		       COALESCE((SELECT s.amount_minor FROM oapo.credit_step s WHERE s.case_id = c.case_id), 0)
		FROM oapo.approval_case c
		WHERE c.case_id = $1`, caseID).Scan(
		&record.CaseID, &record.QuoteDigest, &record.Applicant, &record.Tenant,
		&record.PolicyVersion, &record.Stage, &record.AmountMinor)
	if err != nil {
		return ApprovalCaseRecord{}, Policy{}, nil, fmt.Errorf("read approval case %q: %w", caseID, err)
	}
	var definition []byte
	if err := d.Pool.QueryRow(ctx, `SELECT definition FROM oapo.policy WHERE version = $1`, record.PolicyVersion).Scan(&definition); err != nil {
		return ApprovalCaseRecord{}, Policy{}, nil, fmt.Errorf("read policy %q: %w", record.PolicyVersion, err)
	}
	var policy Policy
	if err := json.Unmarshal(definition, &policy); err != nil {
		return ApprovalCaseRecord{}, Policy{}, nil, fmt.Errorf("decode policy %q: %w", record.PolicyVersion, err)
	}
	if err := policy.Validate(); err != nil {
		return ApprovalCaseRecord{}, Policy{}, nil, err
	}
	delegations, err := d.loadDelegations(ctx)
	if err != nil {
		return ApprovalCaseRecord{}, Policy{}, nil, err
	}
	return record, policy, delegations, nil
}

func (d CaseDatabase) loadDelegations(ctx context.Context) ([]DelegationRecord, error) {
	rows, err := d.Pool.Query(ctx, `
		SELECT delegation_id, delegator, delegate, role,
		       valid_from::text, valid_to::text,
		       amount_cap_minor,
		       COALESCE(case_scope, ''), COALESCE(tenant_scope, ''),
		       (revoked_at IS NOT NULL)
		FROM oapo.delegation
		ORDER BY delegation_id`)
	if err != nil {
		return nil, fmt.Errorf("read approval delegations: %w", err)
	}
	defer rows.Close()
	var out []DelegationRecord
	for rows.Next() {
		var record DelegationRecord
		if err := rows.Scan(&record.ID, &record.Delegator, &record.Delegate, &record.Role,
			&record.ValidFrom, &record.ValidTo, &record.AmountCapMinor,
			&record.CaseScope, &record.TenantScope, &record.Revoked); err != nil {
			return nil, fmt.Errorf("scan approval delegation: %w", err)
		}
		out = append(out, record)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read approval delegations: %w", err)
	}
	return out, nil
}

// AsOfDate parses the deployment's business date (YYYY-MM-DD) used by the
// order-assist reference for delegation periods.
func AsOfDate(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, fmt.Errorf("business date is empty")
	}
	return time.Parse("2006-01-02", value)
}
