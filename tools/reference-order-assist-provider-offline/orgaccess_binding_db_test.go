package orderassistoffline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess"
)

const orgAccessConfirmEnv = "TEI_ORGACCESS_PG_CONFIRM_ISOLATED"
const orgAccessConfirmDB = "tei_org_access"

func requireOrgAccessDisposableDB(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if got := os.Getenv(orgAccessConfirmEnv); got != orgAccessConfirmDB {
		t.Fatalf("%s must be %q before a test may replace oapo schema (got %q)", orgAccessConfirmEnv, orgAccessConfirmDB, got)
	}
	var db string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&db); err != nil {
		t.Fatalf("read database identity: %v", err)
	}
	if db != orgAccessConfirmDB {
		t.Fatalf("connected database is %q; refusing destructive fixture operations", db)
	}
}

func TestCaseDatabaseReadsTheExistingTablesAndMappings(t *testing.T) {
	dsn := os.Getenv("TEI_ORGACCESS_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ORGACCESS_PG_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	requireOrgAccessDisposableDB(t, ctx, pool)

	// oapo is a fixed schema in the order-assist reference; this test owns the
	// specifically confirmed disposable database and recreates the schema.
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS oapo CASCADE"); err != nil {
		t.Fatalf("drop oapo: %v", err)
	}
	for _, statement := range []string{
		`CREATE SCHEMA oapo`,
		`CREATE TABLE oapo.policy (
			version text PRIMARY KEY,
			definition jsonb NOT NULL
		)`,
		`CREATE TABLE oapo.approval_case (
			case_id text PRIMARY KEY,
			quote_digest text NOT NULL,
			applicant text,
			tenant text NOT NULL,
			policy_version text NOT NULL,
			stage text
		)`,
		`CREATE TABLE oapo.credit_step (
			case_id text PRIMARY KEY,
			amount_minor bigint NOT NULL
		)`,
		`CREATE TABLE oapo.delegation (
			delegation_id bigserial PRIMARY KEY,
			delegator text NOT NULL,
			delegate text NOT NULL,
			role text NOT NULL,
			valid_from date NOT NULL,
			valid_to date NOT NULL,
			amount_cap_minor bigint,
			case_scope text,
			tenant_scope text,
			revoked_at timestamptz
		)`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("oapo schema: %v", err)
		}
	}

	policyRaw, err := os.ReadFile(filepath.Join("testdata", "approval-policy-v1.json"))
	if err != nil {
		t.Fatalf("policy fixture: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.policy (version, definition) VALUES ($1, $2)`,
		"discount-approval/v1", string(policyRaw)); err != nil {
		t.Fatalf("insert policy: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.approval_case
		(case_id, quote_digest, applicant, tenant, policy_version, stage)
		VALUES ('case-1001', 'sha256:1001', 'principal-applicant', 'tenant-a', 'discount-approval/v1', 'S1-manager')`); err != nil {
		t.Fatalf("insert case: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.credit_step (case_id, amount_minor) VALUES ('case-1001', 300000)`); err != nil {
		t.Fatalf("insert credit step: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.delegation
		(delegator, delegate, role, valid_from, valid_to, amount_cap_minor, case_scope, tenant_scope)
		VALUES ('principal-manager', 'principal-delegate', 'manager', '2026-12-10', '2026-12-20', 300000, 'case-1001', 'tenant-a')`); err != nil {
		t.Fatalf("insert delegation: %v", err)
	}

	mappingSchema := fmt.Sprintf("orgaccess_binding_%d", time.Now().UnixNano())
	db, err := NewCaseDatabase(pool, mappingSchema)
	if err != nil {
		t.Fatalf("case database: %v", err)
	}
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+mappingSchema); err != nil {
		t.Fatalf("create mapping schema: %v", err)
	}
	defer func() { _, _ = pool.Exec(context.Background(), "DROP SCHEMA "+mappingSchema+" CASCADE") }()
	for _, statement := range db.MappingSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("mapping schema: %v", err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO "` + mappingSchema + `".person_principal (principal_id, person_id) VALUES
			('principal-manager', 'person-01'), ('principal-delegate', 'person-02'), ('principal-applicant', 'person-03')`,
		`INSERT INTO "` + mappingSchema + `".policy_role (policy_role, org_role, include_responsibility, include_supervisor) VALUES
			('manager', 'approver', true, false), ('sales-head', 'approver', false, true)`,
		`INSERT INTO "` + mappingSchema + `".case_handling_unit (case_id, org_unit_id) VALUES ('case-1001', 'unit-sales')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed mapping: %v", err)
		}
	}

	binding, err := db.LoadBinding(ctx)
	if err != nil {
		t.Fatalf("load binding: %v", err)
	}
	record, policy, delegationRecords, err := db.LoadCase(ctx, "case-1001")
	if err != nil {
		t.Fatalf("load case: %v", err)
	}
	if record.CaseID != "case-1001" || record.QuoteDigest != "sha256:1001" ||
		record.Applicant != "principal-applicant" || record.Tenant != "tenant-a" ||
		record.AmountMinor != 300000 || record.PolicyVersion != "discount-approval/v1" || record.Stage != "S1-manager" {
		t.Fatalf("case record: %+v", record)
	}
	if policy.Version != "discount-approval/v1" || len(policy.Stages) != 3 {
		t.Fatalf("policy: %+v", policy)
	}
	if len(delegationRecords) != 1 || delegationRecords[0].Delegator != "principal-manager" ||
		delegationRecords[0].AmountCapMinor == nil || *delegationRecords[0].AmountCapMinor != 300000 {
		t.Fatalf("delegation records: %+v", delegationRecords)
	}

	approvalCase, approvalPolicy, err := binding.Case(record, policy)
	if err != nil {
		t.Fatalf("case binding: %v", err)
	}
	if approvalCase.Applicant != "person-03" || approvalCase.HandlingUnit != "unit-sales" ||
		approvalPolicy.RequiredRole != "approver" {
		t.Fatalf("mapped case: %+v %+v", approvalCase, approvalPolicy)
	}
	// The declared responsibility basis must arrive from the database row.
	if !approvalPolicy.IncludeResponsibility || approvalPolicy.IncludeSupervisor {
		t.Fatalf("policy_role responsibility declaration was not read: %+v", approvalPolicy)
	}
	delegations, err := binding.Delegations(delegationRecords)
	if err != nil {
		t.Fatalf("delegation binding: %v", err)
	}
	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	decision, err := orgaccess.DecideApproval(bindingDataset(), delegations, orgaccess.ApprovalRequest{
		Case: approvalCase, Actor: "person-01", Action: "approve",
		ExpectedQuoteDigest: approvalCase.QuoteDigest, Policy: approvalPolicy, AsOf: asOf,
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Outcome != orgaccess.DecisionEligible || decision.Reason != orgaccess.ReasonRole {
		t.Fatalf("decision: %+v", decision)
	}
	agentDecision, err := orgaccess.DecideApproval(bindingDataset(), delegations, orgaccess.ApprovalRequest{
		Case: approvalCase, Actor: "person-02", Action: "approve",
		ExpectedQuoteDigest: approvalCase.QuoteDigest, Policy: approvalPolicy, AsOf: asOf,
	})
	if err != nil {
		t.Fatalf("agent decision: %v", err)
	}
	if agentDecision.Outcome != orgaccess.DecisionEligible || agentDecision.DelegationID != "1" ||
		agentDecision.OnBehalfOf != "person-01" {
		t.Fatalf("agent decision: %+v", agentDecision)
	}

	// A missing case and a missing source are errors, not empty cases.
	if _, _, _, err := db.LoadCase(ctx, "case-unknown"); err == nil {
		t.Fatal("expected a missing-case error")
	}
	if _, err := pool.Exec(ctx, "DROP TABLE oapo.policy"); err != nil {
		t.Fatalf("drop policy: %v", err)
	}
	if _, _, _, err := db.LoadCase(ctx, "case-1001"); err == nil {
		t.Fatal("expected a missing-policy-table error")
	}
	if _, err := NewCaseDatabase(nil, mappingSchema); err == nil {
		t.Fatal("expected a nil-pool error")
	}
	if _, err := NewCaseDatabase(pool, "BadSchema"); err == nil {
		t.Fatal("expected an invalid-schema error")
	}
}
