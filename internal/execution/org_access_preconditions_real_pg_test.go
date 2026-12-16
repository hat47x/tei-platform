package execution_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/security/orgaccess"
	orgpostgres "tei/internal/security/orgaccess/postgres"
	"tei/internal/semantic"
)

// The whole chain is read from real PostgreSQL organization tables: the shipped
// loader reads the Dataset, orgaccess decides eligibility, the adapter turns
// that decision into the run plan's stop condition, and the production runner
// either runs the step or refuses it.
//
// Nothing here is a Provider effect, a receipt or an acceptance. It proves the
// connection between the organization records and the unattended gate, which is
// the part that was previously only present in the reference tool.
func TestOrgAccessPreconditionsGateARunPlanDecidedFromRealPostgres(t *testing.T) {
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

	// A dedicated schema in the caller's disposable database. The caller owns
	// which database the DSN names; this test creates and drops only its own
	// schema, and never drops or recreates another schema.
	schema := fmt.Sprintf("orgaccess_exec_%d", time.Now().UnixNano())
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
			t.Fatalf("organization schema: %v", err)
		}
	}

	from := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	for _, statement := range []string{
		`INSERT INTO ` + schema + `.person (person_id) VALUES ('person-manager'), ('person-head'), ('person-applicant')`,
		`INSERT INTO ` + schema + `.org_unit (org_unit_id, supervisor_id) VALUES ('unit-sales', NULL)`,
		// The manager and the applicant have a current affiliation. The head's
		// affiliation expired, so a stale role must not make them a candidate.
		fmt.Sprintf(`INSERT INTO %s.membership (person_id, org_unit_id, valid_from, valid_to) VALUES
			('person-manager', 'unit-sales', '%s', NULL),
			('person-head', 'unit-sales', '%s', '%s'),
			('person-applicant', 'unit-sales', '%s', NULL)`,
			schema, from.Format(time.RFC3339), from.Format(time.RFC3339), asOf.AddDate(0, 0, -1).Format(time.RFC3339), from.Format(time.RFC3339)),
		fmt.Sprintf(`INSERT INTO %s.role_assignment (person_id, role_id, valid_from, valid_to) VALUES
			('person-manager', 'approver', '%s', NULL),
			('person-head', 'approver', '%s', NULL),
			('person-applicant', 'preparer', '%s', NULL)`,
			schema, from.Format(time.RFC3339), from.Format(time.RFC3339), from.Format(time.RFC3339)),
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed organization: %v", err)
		}
	}

	dataset, err := loader.LoadDataset(ctx)
	if err != nil {
		t.Fatalf("load the organization Dataset from PostgreSQL: %v", err)
	}

	approvalCase := orgaccess.Case{
		ID:            "case-real-1",
		QuoteDigest:   "sha256:real-1",
		Applicant:     "person-applicant",
		Tenant:        "tenant-a",
		AmountMinor:   300000,
		HandlingUnit:  "unit-sales",
		PolicyVersion: "discount-approval/v1",
	}
	approvalPolicy := orgaccess.ApprovalPolicy{RequiredRole: "approver"}
	decide := func(actor orgaccess.PersonID) orgaccess.Decision {
		t.Helper()
		decision, err := orgaccess.DecideApproval(dataset, nil, orgaccess.ApprovalRequest{
			Case:                approvalCase,
			Actor:               actor,
			Action:              "approve",
			ExpectedQuoteDigest: approvalCase.QuoteDigest,
			Policy:              approvalPolicy,
			AsOf:                asOf,
		})
		if err != nil {
			t.Fatalf("decide for %s: %v", actor, err)
		}
		return decision
	}

	operation := core.MustCanonicalID("org.approval.decide")
	plan := semantic.RunPlan{
		ID:         "org.case.approve",
		Operations: []core.CanonicalID{operation},
		Autonomy:   "unattended",
	}
	run := func(t *testing.T, actor orgaccess.PersonID) (bool, []execution.StepResult, runlog.Status) {
		t.Helper()
		journal := &orgCaseJournal{}
		called := false
		step := func(_ context.Context, op core.CanonicalID) execution.StepResult {
			called = true
			return execution.StepResult{Operation: string(op), Status: "resolved"}
		}
		// The decision is read once, here, from the real Dataset. The gate
		// receives the answer, not the organization records.
		decisions := func(core.CanonicalID) orgaccess.Decision { return decide(actor) }
		_, results, err := execution.RunPlan(context.Background(), plan, []string{"CASE-R1"}, journal, step,
			execution.CombinePreconditions(execution.OrgAccessPreconditions(decisions)))
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		return called, results, journal.lastStatus(t)
	}

	// The manager holds a current affiliation and the required role.
	if decision := decide("person-manager"); decision.Outcome != orgaccess.DecisionEligible || decision.Reason != orgaccess.ReasonRole {
		t.Fatalf("the manager should be eligible from the real records: %+v", decision)
	}
	t.Run("an eligible actor decided from PostgreSQL runs the step", func(t *testing.T) {
		called, results, status := run(t, "person-manager")
		if !called || len(results) != 1 || results[0].Status != "resolved" || status != runlog.Completed {
			t.Fatalf("the eligible step must run: called=%v results=%+v status=%s", called, results, status)
		}
	})

	// The applicant may not approve their own case, and that is decided from the
	// same records.
	if decision := decide("person-applicant"); decision.Outcome != orgaccess.DecisionIneligible ||
		decision.Reason != orgaccess.ReasonSelfApproval {
		t.Fatalf("the applicant should be refused by self-approval: %+v", decision)
	}
	t.Run("a self-approver decided from PostgreSQL stops the step", func(t *testing.T) {
		called, results, status := run(t, "person-applicant")
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("the self-approval must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
	})

	// The head's affiliation expired, so a stale role is not a candidacy and the
	// decision cannot be reached.
	if decision := decide("person-head"); decision.Outcome != orgaccess.DecisionIneligible {
		t.Fatalf("an expired affiliation must not be a candidacy: %+v", decision)
	}
	t.Run("an expired affiliation decided from PostgreSQL stops the step", func(t *testing.T) {
		called, results, status := run(t, "person-head")
		if called || len(results) != 1 || results[0].Status != "blocked" || status != runlog.Blocked {
			t.Fatalf("the expired affiliation must stop the step: called=%v results=%+v status=%s", called, results, status)
		}
	})
}
