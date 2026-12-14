package reggov

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	effectpostgres "tei/internal/security/effectcommit/postgres"
)

// effectDatabase is the disposable database the existing read acceptance uses.
// This write acceptance uses the same database with its own schema, so one
// disposable PostgreSQL serves both and neither test sees the other's rows.
const effectDatabase = "tei_regulation_governance_e2e"

// fixtureStatements install the effect-commit boundary tables and the two
// tables the example's persistence mapping declares.
//
// The boundary tables are the shape internal/security/effectcommit/postgres
// documents; this fixture does not invent a second boundary. The owner routine
// is the deployment-owned part: it decides, in the caller's transaction,
// whether the exception may be granted or revoked, and it writes the approval
// in the same transaction (the two effect rules the model declares).
func fixtureStatements(schema string) []string {
	return []string{
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".subjects (subject TEXT PRIMARY KEY, role TEXT NOT NULL, disabled BOOLEAN NOT NULL DEFAULT FALSE)",
		"CREATE TABLE " + schema + ".authority (" +
			"application TEXT NOT NULL, capability TEXT NOT NULL, subject TEXT NOT NULL, action TEXT NOT NULL, resource TEXT NOT NULL, " +
			"source TEXT NOT NULL, subject_link BIGINT NOT NULL CHECK (subject_link > 0), membership BIGINT NOT NULL CHECK (membership > 0), " +
			"policy BIGINT NOT NULL CHECK (policy > 0), enabled BOOLEAN NOT NULL, " +
			"PRIMARY KEY (application,capability,subject,action,resource))",
		"CREATE TABLE " + schema + ".objects (application TEXT NOT NULL, resource TEXT NOT NULL, version BIGINT NOT NULL, value BYTEA NOT NULL, PRIMARY KEY(application,resource))",
		"CREATE TABLE " + schema + ".receipts (" +
			"operation_id TEXT PRIMARY KEY, application TEXT NOT NULL, capability TEXT NOT NULL, subject TEXT NOT NULL, action TEXT NOT NULL, " +
			"resource TEXT NOT NULL, request_hash TEXT NOT NULL, resource_version BIGINT NOT NULL)",
		// The example's persistence mapping for governance.exception.
		"CREATE TABLE " + schema + ".governance_exceptions (" +
			"exception_id TEXT PRIMARY KEY, clause_id TEXT NOT NULL, scope_ref TEXT NOT NULL, " +
			"valid_from DATE NOT NULL, valid_to DATE NOT NULL, approved_on DATE NOT NULL, revoked_on DATE, " +
			"requested_by TEXT, approved_by TEXT NOT NULL, approver_role TEXT NOT NULL)",
		// The example's persistence mapping for governance.approval.
		"CREATE TABLE " + schema + ".governance_approvals (" +
			"approval_id TEXT PRIMARY KEY, subject_ref TEXT NOT NULL, approver TEXT NOT NULL, approver_role TEXT NOT NULL, " +
			"approved_on DATE NOT NULL, revoked_on DATE)",
		// The scopes the exception must stay inside. The model's applicability
		// table reads the same scope rows for its period and org unit facts.
		"CREATE TABLE " + schema + ".governance_scopes (" +
			"scope_id TEXT PRIMARY KEY, subject_kind TEXT NOT NULL, subject_ref TEXT NOT NULL, org_unit TEXT NOT NULL, " +
			"valid_from DATE NOT NULL, valid_to DATE)",
		lockAuthorityFunction(schema),
		ownerRoutine(schema),
	}
}

// lockAuthorityFunction is the narrowly granted SECURITY DEFINER function that
// locks the authority row for the transaction. The effect writer needs no
// direct UPDATE privilege on authority; this fixture keeps the same shape so the
// real Runner's authority check is exercised, not a stand-in.
func lockAuthorityFunction(schema string) string {
	return `CREATE FUNCTION ` + schema + `.lock_authority(
		p_application TEXT, p_capability TEXT, p_subject TEXT, p_action TEXT, p_resource TEXT,
		p_source TEXT, p_subject_link BIGINT, p_membership BIGINT, p_policy BIGINT)
		RETURNS BOOLEAN LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $lock$
		DECLARE v_source TEXT; v_link BIGINT; v_membership BIGINT; v_policy BIGINT; v_enabled BOOLEAN;
		BEGIN
			SELECT source,subject_link,membership,policy,enabled
			INTO v_source,v_link,v_membership,v_policy,v_enabled
			FROM ` + schema + `.authority
			WHERE application=p_application AND capability=p_capability AND subject=p_subject
			AND action=p_action AND resource=p_resource FOR UPDATE;
			IF NOT FOUND THEN RETURN FALSE; END IF;
			IF v_source='' OR v_link<=0 OR v_membership<=0 OR v_policy<=0 THEN
				RAISE EXCEPTION 'invalid authority version';
			END IF;
			RETURN v_enabled AND v_source=p_source AND v_link=p_subject_link AND
				v_membership=p_membership AND v_policy=p_policy;
		END $lock$`
}

// ownerRoutine is the deployment-owned decision for one granted or revoked
// exception. Every business refusal is a negative return (a business denial),
// never an exception: an exception would be reported as a technical failure,
// which is the wrong axis for "the period is not stated" or "the same person
// requested and approved".
//
// The positive return is the new resource version; 0 is a resource-version
// conflict; -1 is the Owner's business denial; -2 is invalid Owner input. Other
// negatives are contract violations.
func ownerRoutine(schema string) string {
	return `CREATE FUNCTION ` + schema + `.apply_owner_effect(
		p_application TEXT, p_resource TEXT, p_expected BIGINT, p_payload BYTEA, p_operation TEXT)
		RETURNS BIGINT LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $owner$
		DECLARE
			v_body JSONB;
			v_version BIGINT;
			v_id TEXT;
			v_clause TEXT;
			v_scope TEXT;
			v_from DATE;
			v_to DATE;
			v_approved_on DATE;
			v_revoked_on DATE;
			v_existing_revoked DATE;
			v_requester TEXT;
			v_approver TEXT;
			v_role TEXT;
			v_scope_from DATE;
			v_scope_to DATE;
		BEGIN
			IF p_resource <> 'governance.exception' THEN
				RETURN -2;
			END IF;
			v_body := convert_from(p_payload, 'UTF8')::JSONB;
			v_id := v_body->>'exceptionId';
			IF v_id IS NULL OR v_id = '' THEN
				RETURN -2;
			END IF;
			v_revoked_on := NULLIF(v_body->>'revokedOn', '')::DATE;

			IF v_revoked_on IS NULL THEN
				-- Grant: the declared exception rules decide whether the record
				-- may be written at all.
				v_clause := v_body->>'clauseId';
				v_scope := v_body->>'scopeRef';
				v_from := NULLIF(v_body->>'validFrom', '')::DATE;
				v_to := NULLIF(v_body->>'validTo', '')::DATE;
				v_approved_on := NULLIF(v_body->>'approvedOn', '')::DATE;
				v_requester := v_body->>'requestedBy';
				v_approver := v_body->>'approvedBy';
				v_role := v_body->>'approverRole';
				IF v_clause IS NULL OR v_scope IS NULL OR v_from IS NULL OR v_to IS NULL
					OR v_approved_on IS NULL OR v_requester IS NULL OR v_requester = ''
					OR v_approver IS NULL OR v_approver = '' OR v_role IS NULL OR v_role = '' THEN
					RETURN -2;
				END IF;
				-- governance.exception.valid_from_not_after_valid_to
				IF v_from > v_to THEN RETURN -1; END IF;
				-- governance.exception.approved_not_after_valid_from
				IF v_approved_on > v_from THEN RETURN -1; END IF;
				-- governance.exception.requester_differs_from_approver
				IF v_requester = v_approver THEN RETURN -1; END IF;
				-- The named scope must exist and cover the exception period. A
				-- grant whose period the scope does not cover cannot be
				-- recorded; the applicability table reads the same period.
				SELECT valid_from, valid_to INTO v_scope_from, v_scope_to
					FROM ` + schema + `.governance_scopes WHERE scope_id = v_scope;
				IF NOT FOUND THEN RETURN -1; END IF;
				IF v_from < v_scope_from OR (v_scope_to IS NOT NULL AND v_to > v_scope_to) THEN RETURN -1; END IF;
				-- The exception id is the business identity: a second grant is
				-- not a new exception.
				IF EXISTS (SELECT 1 FROM ` + schema + `.governance_exceptions WHERE exception_id = v_id) THEN RETURN -1; END IF;
				INSERT INTO ` + schema + `.governance_exceptions
					(exception_id, clause_id, scope_ref, valid_from, valid_to, approved_on, revoked_on, requested_by, approved_by, approver_role)
					VALUES (v_id, v_clause, v_scope, v_from, v_to, v_approved_on, NULL, v_requester, v_approver, v_role);
				-- effect-rule governance.exception.requires_approval: the
				-- approval is written in the SAME transaction, so a failure
				-- leaves neither row.
				INSERT INTO ` + schema + `.governance_approvals
					(approval_id, subject_ref, approver, approver_role, approved_on, revoked_on)
					VALUES ('APR-' || v_id, v_scope, v_approver, v_role, v_approved_on, NULL);
			ELSE
				-- Revoke: both the exception and its approval carry the same
				-- revocation moment.
				SELECT approved_on, revoked_on INTO v_approved_on, v_existing_revoked
					FROM ` + schema + `.governance_exceptions WHERE exception_id = v_id FOR UPDATE;
				IF NOT FOUND THEN RETURN -1; END IF;
				-- A second revocation of the same exception is not a new fact.
				IF v_existing_revoked IS NOT NULL THEN RETURN -1; END IF;
				-- governance.exception.revocation_not_before_approval
				IF v_revoked_on < v_approved_on THEN RETURN -1; END IF;
				UPDATE ` + schema + `.governance_exceptions SET revoked_on = v_revoked_on
					WHERE exception_id = v_id AND revoked_on IS NULL;
				IF NOT FOUND THEN RETURN -1; END IF;
				-- effect-rule governance.exception.revocation_withdraws_approval
				UPDATE ` + schema + `.governance_approvals SET revoked_on = v_revoked_on
					WHERE approval_id = 'APR-' || v_id AND revoked_on IS NULL;
				IF NOT FOUND THEN RETURN -1; END IF;
			END IF;

			UPDATE ` + schema + `.objects SET value = p_payload, version = version + 1
				WHERE application = p_application AND resource = p_resource AND version = p_expected
				RETURNING version INTO v_version;
			IF NOT FOUND THEN RETURN 0; END IF;
			RETURN v_version;
		END $owner$`
}

// effectFixture is one disposable schema with the boundary and the owner routine.
type effectFixture struct {
	pool     *pgxpool.Pool
	schema   string
	provider effectpostgres.Provider
}

// openEffectFixture installs the fixture in its own schema. A missing DSN skips
// the test; a skip is not a pass, and the workflow that runs this file rejects
// a skip that names the DSN.
func openEffectFixture(t *testing.T) *effectFixture {
	t.Helper()
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the regulation governance effect was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != effectDatabase {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(pool.Close)
	var actualName string
	if err := pool.QueryRow(ctx, "select current_database()").Scan(&actualName); err != nil || actualName != effectDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}
	hash := sha256.Sum256([]byte(t.Name()))
	schema := "reg_effect_" + hex.EncodeToString(hash[:8])
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("cannot drop the fixture schema: %v", err)
		}
	})
	for _, statement := range fixtureStatements(schema) {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("cannot install the fixture: %v\n%s", err, statement)
		}
	}
	for _, seed := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO " + schema + ".subjects(subject,role,disabled) VALUES('governance-admin','GOVERNANCE_ADMIN',FALSE)", nil},
		{"INSERT INTO " + schema + ".authority(application,capability,subject,action,resource,source,subject_link,membership,policy,enabled) VALUES" +
			"('governance_administration','governance.exception.grant','governance-admin','create','governance.exception','reference/fixture',1,1,1,TRUE)," +
			"('governance_administration','governance.exception.revoke','governance-admin','update','governance.exception','reference/fixture',1,1,1,TRUE)", nil},
		{"INSERT INTO " + schema + ".objects(application,resource,version,value) VALUES('governance_administration','governance.exception',0,'\\x00')", nil},
		{"INSERT INTO " + schema + ".governance_scopes(scope_id,subject_kind,subject_ref,org_unit,valid_from,valid_to) VALUES" +
			"('SC-SALES-01','organization','sales','sales','2026-01-01','2026-12-31')", nil},
	} {
		if _, err := pool.Exec(ctx, seed.sql, seed.args...); err != nil {
			t.Fatalf("cannot seed the fixture: %v\n%s", err, seed.sql)
		}
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, schema)
	if err != nil {
		t.Fatalf("cannot configure the effect-commit provider: %v", err)
	}
	return &effectFixture{pool: pool, schema: schema, provider: provider}
}

// count counts the fixture's rows in one table.
func (f *effectFixture) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), "SELECT count(*) FROM "+f.schema+"."+table).Scan(&n); err != nil {
		t.Fatalf("cannot count %s: %v", table, err)
	}
	return n
}

// text reads one nullable text column of one row. A missing row fails the test.
func (f *effectFixture) text(t *testing.T, query string) *string {
	t.Helper()
	var value *string
	if err := f.pool.QueryRow(context.Background(), query).Scan(&value); err != nil {
		t.Fatalf("cannot read %q: %v", query, err)
	}
	return value
}

// version reads the recorded resource version.
func (f *effectFixture) version(t *testing.T) int64 {
	t.Helper()
	var version int64
	if err := f.pool.QueryRow(context.Background(),
		"SELECT version FROM "+f.schema+".objects WHERE application='governance_administration' AND resource='governance.exception'").Scan(&version); err != nil {
		t.Fatalf("cannot read the resource version: %v", err)
	}
	return version
}

// validRecord is an exception the declared rules accept: the period is stated
// and ordered, the approval precedes the start, and the requester differs from
// the approver. The scope covers the period.
func validRecord() exceptionRecord {
	return exceptionRecord{
		ExceptionID:  "EX-SALES-01",
		ClauseID:     "CL-4.2",
		ScopeRef:     "SC-SALES-01",
		ValidFrom:    "2026-04-01",
		ValidTo:      "2026-06-30",
		ApprovedOn:   "2026-03-15",
		RequestedBy:  "sato",
		ApprovedBy:   "suzuki",
		ApproverRole: "governance_admin",
	}
}

// revokedRecord is the revocation of validRecord: the same identity, the same
// approval, and a revocation moment after the approval.
func revokedRecord(revokedOn string) exceptionRecord {
	record := validRecord()
	record.RevokedOn = revokedOn
	return record
}
