package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess"
	orgpostgres "tei/internal/security/orgaccess/postgres"
)

func TestLoaderReadsTheOrganizationDatasetFromRealPostgres(t *testing.T) {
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

	schema := fmt.Sprintf("orgaccess_ds_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	loader, err := orgpostgres.New(pool, schema)
	if err != nil {
		t.Fatalf("loader: %v", err)
	}
	for _, statement := range loader.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("schema: %v", err)
		}
	}

	from := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	expiredFrom := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	expiredTo := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	statements := []string{
		`INSERT INTO ` + schema + `.person (person_id) VALUES ('person-01'), ('person-02'), ('person-03')`,
		`INSERT INTO ` + schema + `.org_unit (org_unit_id, supervisor_id) VALUES ('unit-sales', 'unit-division'), ('unit-division', NULL)`,
		`INSERT INTO ` + schema + `.position (position_id, org_unit_id) VALUES ('position-manager', 'unit-sales')`,
		fmt.Sprintf(`INSERT INTO %s.membership (person_id, org_unit_id, valid_from, valid_to)
			VALUES ('person-01', 'unit-sales', '%s', NULL), ('person-02', 'unit-sales', '%s', NULL), ('person-03', 'unit-sales', '%s', '%s')`,
			schema, from.Format(time.RFC3339), from.Format(time.RFC3339), expiredFrom.Format(time.RFC3339), expiredTo.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO %s.occupancy (person_id, position_id, valid_from, valid_to)
			VALUES ('person-01', 'position-manager', '%s', NULL)`, schema, from.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO %s.role_assignment (person_id, role_id, valid_from, valid_to)
			VALUES ('person-01', 'approver', '%s', NULL), ('person-03', 'preparer', '%s', NULL)`, schema, from.Format(time.RFC3339), from.Format(time.RFC3339)),
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	dataset, err := loader.LoadDataset(ctx)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(dataset.Persons) != 3 || len(dataset.OrgUnits) != 2 || len(dataset.Memberships) != 3 ||
		len(dataset.Positions) != 1 || len(dataset.Occupancies) != 1 ||
		len(dataset.RoleAssignments) != 2 {
		t.Fatalf("unexpected dataset sizes: %+v", dataset)
	}
	if dataset.OrgUnits[0].ID != "unit-division" || dataset.OrgUnits[1].SupervisorID != "unit-division" {
		t.Fatalf("org unit order/content: %+v", dataset.OrgUnits)
	}

	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	approvalCase := orgaccess.Case{
		ID: "case-1001", QuoteDigest: "sha256:1001", Applicant: "person-03",
		Tenant: "tenant-a", AmountMinor: 300000, HandlingUnit: "unit-sales", PolicyVersion: "v1",
	}
	policy := orgaccess.ApprovalPolicy{RequiredRole: "approver", IncludeResponsibility: false, IncludeSupervisor: false}
	candidates, err := orgaccess.ResolveCandidates(dataset, approvalCase, policy, asOf)
	if err != nil {
		t.Fatalf("candidates: %v", err)
	}
	if candidates.Status != orgaccess.CandidatesResolved || candidates.Candidates[0].PersonID != "person-01" {
		t.Fatalf("candidates: %+v", candidates)
	}
	decision, err := orgaccess.DecideApproval(dataset, nil, orgaccess.ApprovalRequest{
		Case: approvalCase, Actor: "person-01", Action: "approve",
		ExpectedQuoteDigest: "sha256:1001", Policy: policy, AsOf: asOf,
	})
	if err != nil {
		t.Fatalf("decide: %v", err)
	}
	if decision.Outcome != orgaccess.DecisionEligible || decision.Reason != orgaccess.ReasonRole {
		t.Fatalf("decision: %+v", decision)
	}

	// A missing source is an error, not an empty organization.
	if _, err := pool.Exec(ctx, "DROP TABLE "+schema+".role_assignment"); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	if _, err := loader.LoadDataset(ctx); err == nil {
		t.Fatal("expected a missing-table error")
	}

	// Configuration failures are refused before a read.
	if _, err := orgpostgres.New(nil, schema); err == nil {
		t.Fatal("expected a nil-pool error")
	}
	if _, err := orgpostgres.New(pool, "BadSchema"); err == nil {
		t.Fatal("expected an invalid-schema error")
	}
}
