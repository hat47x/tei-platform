package postgres_test

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"strings"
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
	expiredTo := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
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
			VALUES ('person-01', 'approver', '%s', NULL), ('person-03', 'approver', '%s', NULL)`, schema, from.Format(time.RFC3339), from.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO %s.responsibility (person_id, org_unit_id, valid_from, valid_to)
			VALUES ('person-02', 'unit-sales', '%s', NULL)`, schema, from.Format(time.RFC3339)),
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
		len(dataset.RoleAssignments) != 2 || len(dataset.Responsibilities) != 1 {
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
	assertCandidates := func(t *testing.T, got orgaccess.CandidateSet, status orgaccess.CandidateStatus, want []orgaccess.Candidate) {
		t.Helper()
		if got.Status != status || len(got.Reasons) != 0 || !reflect.DeepEqual(got.Candidates, want) {
			t.Fatalf("candidates: %+v, want %s %+v", got, status, want)
		}
	}
	role01 := orgaccess.Candidate{PersonID: "person-01", Bases: []orgaccess.CandidateBasis{orgaccess.BasisRole}}
	role03 := orgaccess.Candidate{PersonID: "person-03", Bases: []orgaccess.CandidateBasis{orgaccess.BasisRole}}
	assertCandidates(t, candidates, orgaccess.CandidatesResolved, []orgaccess.Candidate{role01})
	// Both people hold the same active role. The membership end, not the
	// role or applicant identity, must be what changes the candidate set.
	for _, tc := range []struct {
		name   string
		at     time.Time
		status orgaccess.CandidateStatus
		want   []orgaccess.Candidate
	}{
		{"before end", expiredTo.Add(-time.Microsecond), orgaccess.CandidatesMultiple, []orgaccess.Candidate{role01, role03}},
		{"at end", expiredTo, orgaccess.CandidatesResolved, []orgaccess.Candidate{role01}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := orgaccess.ResolveCandidates(dataset, approvalCase, policy, tc.at)
			if err != nil {
				t.Fatal(err)
			}
			assertCandidates(t, got, tc.status, tc.want)
		})
	}
	withResponsibility := policy
	withResponsibility.IncludeResponsibility = true
	got, err := orgaccess.ResolveCandidates(dataset, approvalCase, withResponsibility, asOf)
	if err != nil {
		t.Fatal(err)
	}
	assertCandidates(t, got, orgaccess.CandidatesMultiple, []orgaccess.Candidate{
		role01,
		{PersonID: "person-02", Bases: []orgaccess.CandidateBasis{orgaccess.BasisResponsibility}},
	})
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

func TestLoaderKeepsDeploymentSchemaFixed(t *testing.T) {
	var unconfigured orgpostgres.Loader
	if got := unconfigured.SchemaSQL(); len(got) != 0 {
		t.Fatalf("unconfigured loader exposed DDL: %v", got)
	}
	if _, err := unconfigured.LoadDataset(context.Background()); err == nil {
		t.Fatal("unconfigured loader must refuse reading")
	}

	// No database connection is needed to validate the identifier or render DDL.
	pool := &pgxpool.Pool{}
	for _, name := range []string{"", "BadSchema", "a.b", "a;drop", "a\"b"} {
		if _, err := orgpostgres.New(pool, name); err == nil {
			t.Errorf("invalid identifier accepted: %q", name)
		}
	}
	loader, err := orgpostgres.New(pool, "select")
	if err != nil {
		t.Fatal(err)
	}
	statements := loader.SchemaSQL()
	if len(statements) != 11 {
		t.Fatalf("DDL count = %d, want 11", len(statements))
	}
	for _, statement := range statements {
		if !strings.Contains(statement, `"select".`) {
			t.Errorf("schema identifier is not quoted: %s", statement)
		}
	}
}
