package orderassistoffline

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/orgaccess"
	orgpostgres "tei/internal/security/orgaccess/postgres"
)

// TestDecideThroughOrgAccessGatesTheExistingBusinessOperation composes
// organization eligibility with the existing order-assist authorization and
// approval transaction. The database is disposable and dedicated.
func TestDecideThroughOrgAccessGatesTheExistingBusinessOperation(t *testing.T) {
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
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS oapo CASCADE"); err != nil {
		t.Fatalf("drop oapo: %v", err)
	}
	statements := []string{
		`CREATE SCHEMA oapo`,
		`CREATE TABLE oapo.clock (id int PRIMARY KEY, seq bigint NOT NULL, business_date date NOT NULL)`,
		`CREATE TABLE oapo.policy (version text PRIMARY KEY, digest text NOT NULL, definition jsonb NOT NULL, active_for_new_cases boolean NOT NULL DEFAULT false)`,
		`CREATE TABLE oapo.quote (quote_id text PRIMARY KEY, status text NOT NULL, digest text NOT NULL, revalidation jsonb)`,
		`CREATE TABLE oapo.credit_step (case_id text PRIMARY KEY, amount_minor bigint NOT NULL)`,
		`CREATE TABLE oapo.principal (principal_id text PRIMARY KEY, role text NOT NULL, tenant text NOT NULL)`,
		`CREATE TABLE oapo.approval_case (
			case_id text PRIMARY KEY, quote_id text NOT NULL, quote_digest text NOT NULL,
			policy_version text NOT NULL, policy_digest text NOT NULL, stage text,
			status text NOT NULL, opened_seq bigint NOT NULL, history jsonb NOT NULL DEFAULT '[]',
			applicant text, tenant text NOT NULL)`,
		`CREATE TABLE oapo.approval_action (
			action_id bigserial PRIMARY KEY, case_id text NOT NULL, policy_version text NOT NULL,
			stage text NOT NULL, decision text NOT NULL, actor text NOT NULL, on_behalf_of text,
			delegation_id bigint, quote_digest text NOT NULL, business_date date NOT NULL,
			seq bigint NOT NULL, valid boolean NOT NULL, invalidated_reason text, migrated_from text)`,
		`CREATE TABLE oapo.event (
			seq bigint PRIMARY KEY, kind text NOT NULL, quote_id text, case_id text, detail jsonb NOT NULL)`,
		`CREATE TABLE oapo.delegation (
			delegation_id bigserial PRIMARY KEY, delegator text NOT NULL, delegate text NOT NULL,
			role text NOT NULL, valid_from date NOT NULL, valid_to date NOT NULL,
			amount_cap_minor bigint, case_scope text, tenant_scope text, revoked_at timestamptz)`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create oapo schema: %v", err)
		}
	}

	policy, err := LoadPolicy("testdata/approval-policy-v1.json")
	if err != nil {
		t.Fatalf("load policy: %v", err)
	}
	policyBytes, err := os.ReadFile("testdata/approval-policy-v1.json")
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.policy (version, digest, definition, active_for_new_cases)
		VALUES ($1, $2, $3, true)`, policy.Version, policyDigest(policy), string(policyBytes)); err != nil {
		t.Fatalf("insert policy: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.clock (id, seq, business_date) VALUES (1, 0, '2026-12-14')`); err != nil {
		t.Fatalf("insert clock: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.quote (quote_id, status, digest, revalidation)
		VALUES ('Q-1', 'valid', 'sha256:1001', '{"judgment":{"result":{"netMinor":300000}}}')`); err != nil {
		t.Fatalf("insert quote: %v", err)
	}
	for _, row := range []struct{ caseID, stage string }{
		{"CASE-1", "S1-manager"},
		{"CASE-2", "S2-sales-head"},
		{"CASE-3", "S1-manager"},
		{"CASE-4", "S1-manager"},
		{"CASE-5", "S1-manager"},
		{"CASE-6", "S1-manager"},
		{"CASE-7", "S1-manager"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO oapo.approval_case
			(case_id, quote_id, quote_digest, policy_version, policy_digest, stage, status, opened_seq, applicant, tenant)
			VALUES ($1, 'Q-1', 'sha256:1001', $2, $3, $4, 'pending', 1, 'principal-applicant', 'tenant-a')`,
			row.caseID, policy.Version, policyDigest(policy), row.stage); err != nil {
			t.Fatalf("insert case: %v", err)
		}
	}
	for _, principal := range []struct{ id, role string }{
		{"principal-manager", "manager"},
		{"principal-delegate", "sales"},
		{"principal-applicant", "sales"},
		{"principal-runtime-denied", "sales"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO oapo.principal (principal_id, role, tenant) VALUES ($1, $2, 'tenant-a')`,
			principal.id, principal.role); err != nil {
			t.Fatalf("insert principal: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO oapo.delegation
		(delegator, delegate, role, valid_from, valid_to, amount_cap_minor, case_scope, tenant_scope)
		VALUES ('principal-manager', 'principal-delegate', 'sales-head', '2026-12-10', '2026-12-20', 300000, 'CASE-2', 'tenant-a')`); err != nil {
		t.Fatalf("insert delegation: %v", err)
	}

	mappingSchema := fmt.Sprintf("orgaccess_exec_%d", time.Now().UnixNano())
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
			t.Fatalf("mapping DDL: %v", err)
		}
	}
	organization, err := orgpostgres.New(pool, mappingSchema)
	if err != nil {
		t.Fatalf("organization Dataset loader: %v", err)
	}
	for _, statement := range organization.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("organization DDL: %v", err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO "` + mappingSchema + `".person (person_id) VALUES ('person-01'), ('person-02'), ('person-03')`,
		`INSERT INTO "` + mappingSchema + `".org_unit (org_unit_id, supervisor_id) VALUES ('unit-sales', NULL)`,
		`INSERT INTO "` + mappingSchema + `".membership (person_id, org_unit_id, valid_from, valid_to) VALUES
			('person-01', 'unit-sales', '2025-04-01', NULL), ('person-02', 'unit-sales', '2025-04-01', NULL), ('person-03', 'unit-sales', '2025-04-01', NULL)`,
		`INSERT INTO "` + mappingSchema + `".role_assignment (person_id, role_id, valid_from, valid_to) VALUES
			('person-01', 'approver', '2025-04-01', NULL), ('person-03', 'preparer', '2025-04-01', NULL)`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("organization seed: %v", err)
		}
	}
	for _, statement := range []string{
		`INSERT INTO "` + mappingSchema + `".person_principal (principal_id, person_id) VALUES
			('principal-manager', 'person-01'), ('principal-delegate', 'person-02'), ('principal-applicant', 'person-03'), ('principal-runtime-denied', 'person-01')`,
		`INSERT INTO "` + mappingSchema + `".policy_role (policy_role, org_role) VALUES ('manager', 'approver'), ('sales-head', 'approver'), ('director', 'approver')`,
		`INSERT INTO "` + mappingSchema + `".case_handling_unit (case_id, org_unit_id) VALUES ('CASE-1', 'unit-sales'), ('CASE-2', 'unit-sales'), ('CASE-3', 'unit-sales'), ('CASE-4', 'unit-sales'), ('CASE-5', 'unit-sales'), ('CASE-6', 'unit-sales'), ('CASE-7', 'unit-sales')`,
	} {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("mapping seed: %v", err)
		}
	}
	binding, err := db.LoadBinding(ctx)
	if err != nil {
		t.Fatalf("load binding: %v", err)
	}
	server := &Server{Pool: pool}
	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)

	t.Run("eligible manager commits one existing approval", func(t *testing.T) {
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-1", Stage: "S1-manager", Actor: "principal-manager", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("decision: %v", err)
		}
		if outcome.Commit != BusinessApprovalCommitted || outcome.Eligibility.Outcome != orgaccess.DecisionEligible || outcome.Eligibility.Reason != orgaccess.ReasonRole {
			t.Fatalf("outcome: %+v", outcome)
		}
		if outcome.Before == nil || len(outcome.Before.Actions) != 0 || outcome.After == nil ||
			len(outcome.After.Actions) != 1 || outcome.After.Stage != "S2-sales-head" ||
			outcome.After.Actions[0].Actor != "principal-manager" {
			t.Fatalf("business evidence: %+v", outcome)
		}
	})

	t.Run("self approval is denied before reaching business operation", func(t *testing.T) {
		before, err := server.Case(ctx, "CASE-4")
		if err != nil {
			t.Fatalf("case before: %v", err)
		}
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-4", Stage: "S1-manager", Actor: "principal-applicant", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("self decision: %v", err)
		}
		if outcome.Commit != BusinessNotAttempted || outcome.Eligibility.Outcome != orgaccess.DecisionIneligible || outcome.Eligibility.Reason != orgaccess.ReasonSelfApproval {
			t.Fatalf("self outcome: %+v", outcome)
		}
		after, err := server.Case(ctx, "CASE-4")
		if err != nil {
			t.Fatalf("case after: %v", err)
		}
		if len(after.Actions) != len(before.Actions) || after.Stage != "S1-manager" || after.Status != "pending" {
			t.Fatalf("ineligible decision changed business state: before=%+v after=%+v", before, after)
		}
	})

	t.Run("eligible delegate executes and records delegation", func(t *testing.T) {
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-2", Stage: "S2-sales-head", Actor: "principal-delegate", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("delegated decision: %v", err)
		}
		if outcome.Commit != BusinessApprovalCommitted || outcome.Eligibility.Outcome != orgaccess.DecisionEligible || outcome.Eligibility.Reason != orgaccess.ReasonDelegation {
			t.Fatalf("delegated outcome: %+v", outcome)
		}
		if outcome.After == nil || len(outcome.After.Actions) != 1 || outcome.After.Actions[0].Actor != "principal-delegate" || outcome.After.Actions[0].OnBehalfOf != "principal-manager" {
			t.Fatalf("delegated action: %+v", outcome.After)
		}
	})

	t.Run("noncandidate never reaches business operation", func(t *testing.T) {
		before, err := server.Case(ctx, "CASE-2")
		if err != nil {
			t.Fatalf("case before: %v", err)
		}
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-2", Stage: "S2-sales-head", Actor: "principal-applicant", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("noncandidate: %v", err)
		}
		if outcome.Commit != BusinessNotAttempted || outcome.Eligibility.Outcome != orgaccess.DecisionIneligible {
			t.Fatalf("noncandidate outcome: %+v", outcome)
		}
		after, err := server.Case(ctx, "CASE-2")
		if err != nil {
			t.Fatalf("case after: %v", err)
		}
		if len(after.Actions) != len(before.Actions) || after.Stage != before.Stage || after.Status != before.Status {
			t.Fatalf("ineligible decision changed business state: before=%+v after=%+v", before, after)
		}
	})

	t.Run("runtime authorization still gates an eligible organization candidate", func(t *testing.T) {
		before, err := server.Case(ctx, "CASE-3")
		if err != nil {
			t.Fatalf("case before: %v", err)
		}
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-3", Stage: "S1-manager", Actor: "principal-runtime-denied", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if !errors.Is(err, ErrNotAuthorized) {
			t.Fatalf("expected runtime authorization refusal, got outcome=%+v err=%v", outcome, err)
		}
		if outcome.Commit != BusinessRefusalRecorded || outcome.EligibilityScope != EligibilityPreflightOnly ||
			outcome.Eligibility.Outcome != orgaccess.DecisionEligible || outcome.Eligibility.Reason != orgaccess.ReasonRole {
			t.Fatalf("eligibility and runtime authorization were conflated: outcome=%+v", outcome)
		}
		var refusalEvents int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM oapo.event WHERE case_id='CASE-3' AND kind='decision-refused'`).Scan(&refusalEvents); err != nil {
			t.Fatalf("read refusal event: %v", err)
		}
		if refusalEvents != 1 {
			t.Fatalf("runtime refusal audit events = %d, want 1", refusalEvents)
		}
		after, err := server.Case(ctx, "CASE-3")
		if err != nil {
			t.Fatalf("case after: %v", err)
		}
		if before.Stage != after.Stage || before.Status != after.Status || len(before.Actions) != len(after.Actions) {
			t.Fatalf("runtime-refused approval action was applied: before=%+v after=%+v", before, after)
		}
	})

	t.Run("real CLI argv reads and commits an eligible case", func(t *testing.T) {
		command := exec.CommandContext(ctx, "go", "run", "./cmd/tei-order-assist-offline", "approve",
			"-org-schema", mappingSchema,
			"-mapping-schema", mappingSchema,
			"-case", "CASE-5",
			"-actor", "principal-manager",
			"-if-match", "sha256:1001",
			"-as-of", asOf.Format(time.RFC3339),
			"-confirm-case", "CASE-5",
		)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		stdout, err := command.Output()
		if err != nil {
			t.Fatalf("CLI exited: %v; stderr=%s", err, stderr.String())
		}
		var wire map[string]any
		if err := json.Unmarshal(stdout, &wire); err != nil {
			t.Fatalf("decode CLI JSON envelope %q: %v", stdout, err)
		}
		decisionWire, ok := wire["decision"].(map[string]any)
		if !ok || decisionWire["eligibilityScope"] != string(EligibilityPreflightOnly) ||
			decisionWire["commit"] != string(BusinessApprovalCommitted) {
			t.Fatalf("CLI JSON lacks distinct lower-camel eligibility/commit fields: %s", stdout)
		}
		var result approvalCLIResult
		if err := json.Unmarshal(stdout, &result); err != nil {
			t.Fatalf("decode CLI result %q: %v", stdout, err)
		}
		if result.CaseID != "CASE-5" || result.Actor != "principal-manager" || result.Stage != "S1-manager" {
			t.Fatalf("CLI request identity: %+v", result)
		}
		if result.Decision.EligibilityScope != EligibilityPreflightOnly ||
			result.Decision.Eligibility.Outcome != orgaccess.DecisionEligible ||
			result.Decision.Commit != BusinessApprovalCommitted {
			t.Fatalf("CLI did not return distinct preflight and commit: %+v", result.Decision)
		}
		after, err := server.Case(ctx, "CASE-5")
		if err != nil {
			t.Fatalf("read CLI-committed case: %v", err)
		}
		if len(after.Actions) != 1 || after.Stage != "S2-sales-head" || after.Actions[0].Actor != "principal-manager" {
			t.Fatalf("CLI approval was not committed: %+v", after)
		}
	})

	t.Run("organization changes after the snapshot are a documented preflight gap", func(t *testing.T) {
		// Capture the organization snapshot BEFORE the change. This value-input
		// variant is the only way to observe the window: the database variant
		// re-reads the tables inside the same call.
		stale := bindingDataset()

		// person-01 loses the current affiliation that the candidate gate needs.
		if _, err := pool.Exec(ctx, `UPDATE "`+mappingSchema+`".membership
			SET valid_to = '2025-06-01' WHERE person_id = 'person-01'`); err != nil {
			t.Fatalf("expire membership: %v", err)
		}

		// 1. The stale snapshot still says person-01 is a candidate, so the
		//    existing business operation runs and commits. This is the gap, not
		//    a desired behaviour; the assertion exists so the limitation cannot
		//    be silently upgraded to a guarantee later.
		gap, err := server.DecideThroughOrgAccess(ctx, db, binding, stale, Decision{
			CaseID: "CASE-6", Stage: "S1-manager", Actor: "principal-manager", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("stale preflight should still reach the operation: %v", err)
		}
		if gap.Commit != BusinessApprovalCommitted || gap.Eligibility.Outcome != orgaccess.DecisionEligible {
			t.Fatalf("stale preflight outcome: %+v", gap)
		}
		if gap.EligibilityScope != EligibilityPreflightOnly {
			t.Fatalf("the wrapper must label this result as preflight-only: %+v", gap.EligibilityScope)
		}

		// 2. The database variant re-reads the organization tables, so the same
		//    request is now refused before the operation. orgaccess itself is
		//    correct; the gap is only the freshness of a caller-supplied value.
		fresh, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-7", Stage: "S1-manager", Actor: "principal-manager", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err != nil {
			t.Fatalf("fresh preflight: %v", err)
		}
		if fresh.Commit != BusinessNotAttempted || fresh.Eligibility.Outcome != orgaccess.DecisionIneligible ||
			fresh.Eligibility.Reason != orgaccess.ReasonNotEligible {
			t.Fatalf("fresh preflight should refuse after the organization change: %+v", fresh)
		}
		var freshActions int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM oapo.approval_action WHERE case_id='CASE-7'`).Scan(&freshActions); err != nil {
			t.Fatalf("count CASE-7 actions: %v", err)
		}
		if freshActions != 0 {
			t.Fatalf("fresh refusal wrote an approval action: %d", freshActions)
		}

		// Restore the affiliation so the following subtests keep their own
		// independent precondition (person-01 must still be a candidate there).
		if _, err := pool.Exec(ctx, `UPDATE "`+mappingSchema+`".membership
			SET valid_to = NULL WHERE person_id = 'person-01'`); err != nil {
			t.Fatalf("restore membership: %v", err)
		}
	})

	if _, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
		CaseID: "CASE-1", Stage: "S1-manager", Actor: "principal-manager", Decision: "sendback", IfMatch: "sha256:1001",
	}, asOf); err == nil {
		t.Fatal("non-approve should be refused before the business operation")
	}

	// A non-refusal failure inside the existing operation must be reported as
	// "unknown", never as "not-attempted" and never as a commit. The quote table
	// is removed last so the existing Decide fails on a plain database error
	// after its case-level checks and before any approval_action write.
	t.Run("unknown after the operation was reached", func(t *testing.T) {
		// CASE-3 holds only a refused attempt so far, so the baseline is 0.
		var before int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM oapo.approval_action WHERE case_id='CASE-3'`).Scan(&before); err != nil {
			t.Fatalf("count approval actions before: %v", err)
		}
		if _, err := pool.Exec(ctx, "DROP TABLE oapo.quote"); err != nil {
			t.Fatalf("drop quote table: %v", err)
		}
		outcome, err := server.DecideThroughOrgAccessFromDatabase(ctx, db, binding, organization, Decision{
			CaseID: "CASE-3", Stage: "S1-manager", Actor: "principal-runtime-denied", Decision: "approve", IfMatch: "sha256:1001",
		}, asOf)
		if err == nil {
			t.Fatal("expected the operation to fail without the quote table")
		}
		if outcome.Commit != BusinessCommitUnknown {
			t.Fatalf("a mid-operation failure must not claim a clean status: %+v", outcome)
		}
		if outcome.Before == nil {
			t.Fatal("the outcome must show the operation was reached before it failed")
		}
		if outcome.After != nil {
			t.Fatalf("a failed operation must not report an after-read: %+v", outcome.After)
		}
		var after int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM oapo.approval_action WHERE case_id='CASE-3'`).Scan(&after); err != nil {
			t.Fatalf("count approval actions after: %v", err)
		}
		if after != before {
			t.Fatalf("the failed operation wrote approval actions: before=%d after=%d", before, after)
		}
		raw, err := json.Marshal(outcome)
		if err != nil {
			t.Fatal(err)
		}
		var wire map[string]any
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		if wire["commit"] != "unknown" {
			t.Fatalf("JSON must report the unknown status: %s", raw)
		}
	})
}

type failedOrganizationDatasetLoader struct {
	err error
}

func (loader failedOrganizationDatasetLoader) LoadDataset(context.Context) (orgaccess.Dataset, error) {
	return orgaccess.Dataset{}, loader.err
}

func TestOrgAccessPreflightErrorsDoNotAttemptCommit(t *testing.T) {
	ctx := context.Background()
	// No connection is opened: these branches must return before using a pool.
	server := &Server{Pool: new(pgxpool.Pool)}
	loadFailure := errors.New("organization dataset unavailable")
	for _, tc := range []struct {
		name string
		call func() (OrgAccessDecisionOutcome, error)
	}{
		{"missing pool", func() (OrgAccessDecisionOutcome, error) {
			return (&Server{}).DecideThroughOrgAccessFromDatabase(ctx, CaseDatabase{}, OrgAccessBinding{}, nil, Decision{}, time.Time{})
		}},
		{"missing loader", func() (OrgAccessDecisionOutcome, error) {
			return server.DecideThroughOrgAccessFromDatabase(ctx, CaseDatabase{}, OrgAccessBinding{}, nil, Decision{}, time.Time{})
		}},
		{"dataset failure", func() (OrgAccessDecisionOutcome, error) {
			return server.DecideThroughOrgAccessFromDatabase(ctx, CaseDatabase{}, OrgAccessBinding{}, failedOrganizationDatasetLoader{err: loadFailure}, Decision{Decision: "approve"}, time.Time{})
		}},
		{"missing pool for value input", func() (OrgAccessDecisionOutcome, error) {
			return (&Server{}).DecideThroughOrgAccess(ctx, CaseDatabase{}, OrgAccessBinding{}, orgaccess.Dataset{}, Decision{}, time.Time{})
		}},
		{"unsupported decision", func() (OrgAccessDecisionOutcome, error) {
			return server.DecideThroughOrgAccess(ctx, CaseDatabase{}, OrgAccessBinding{}, orgaccess.Dataset{}, Decision{Decision: "sendback"}, time.Time{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.call()
			if err == nil || got.Commit != BusinessNotAttempted ||
				got.EligibilityScope != "" || got.Eligibility.Outcome != "" ||
				got.Before != nil || got.After != nil {
				t.Fatalf("preflight error must not invent eligibility or a commit: %+v, err=%v", got, err)
			}
			if tc.name == "dataset failure" && !errors.Is(err, loadFailure) {
				t.Fatalf("dataset error cause was lost: %v", err)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]any
			if err := json.Unmarshal(raw, &wire); err != nil {
				t.Fatal(err)
			}
			if wire["commit"] != "not-attempted" {
				t.Fatalf("preflight commit evidence is missing from JSON: %s", raw)
			}
		})
	}
}
