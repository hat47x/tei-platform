package mdpverify

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
)

// #6091: a deliberately narrow, opt-in reference experiment. The fixture
// permits parallel occurrences. It is not a generated operation or a new
// graph writer. The table lock is deliberately conservative; it is not a
// proposed production locking strategy.
const occurrenceMoveSchema = "tei_mdp_occurrence_move_6091"

// A limited permit approves ONE specific change ONCE; it is not a standing
// delegation. A bound authority row therefore names the operation ID, edge,
// source, destination and expected edge version. The binding columns are
// immutable inputs, not a "consumed" state column: single use follows from
// the unique receipt per operation ID (the same ID can only replay the
// identical request) and from the expected version (a later state of the
// same edge no longer matches). Issuing another permit means a new row with a
// new opaque resource. Withdrawal condition: if limited permits are decided to
// be standing delegations, drop the bound_version/bound_operation match.
const occurrenceMoveDDL = `
CREATE TABLE tei_mdp_occurrence_move_6091.authority (
  application text NOT NULL, capability text NOT NULL, subject text NOT NULL,
  action text NOT NULL, resource text NOT NULL, source text NOT NULL,
  subject_link bigint NOT NULL, membership bigint NOT NULL, policy bigint NOT NULL,
  enabled boolean NOT NULL,
  bound_operation text, bound_edge text, bound_from text, bound_to text, bound_version bigint,
  PRIMARY KEY (application, capability, subject, action, resource),
  CONSTRAINT authority_binding_complete CHECK (
    (bound_operation IS NULL AND bound_edge IS NULL AND bound_from IS NULL
      AND bound_to IS NULL AND bound_version IS NULL)
    OR (bound_operation IS NOT NULL AND bound_edge IS NOT NULL AND bound_from IS NOT NULL
      AND bound_to IS NOT NULL AND bound_version IS NOT NULL AND bound_version > 0
      AND bound_from <> bound_to
      AND resource <> 'school.edge.move')));
CREATE UNIQUE INDEX authority_bound_resource ON tei_mdp_occurrence_move_6091.authority
  (application, resource) WHERE bound_operation IS NOT NULL;
INSERT INTO tei_mdp_occurrence_move_6091.authority VALUES
  ('roster','school.edge.move','legacy-editor','execute','school.edge.move','mdp-authority',1,1,1,TRUE,
   NULL,NULL,NULL,NULL,NULL),
  ('roster','school.edge.move','scoped-editor','execute','fixture-6091-permit-e2-v1','mdp-authority',1,1,1,TRUE,
   'permit/e2-a-b-v1','E-2','P-A','P-B',1);
CREATE TABLE tei_mdp_occurrence_move_6091.receipts (
  operation_id text PRIMARY KEY, application text NOT NULL, capability text NOT NULL,
  subject text NOT NULL, action text NOT NULL, resource text NOT NULL,
  request_hash text NOT NULL, resource_version bigint NOT NULL,
  CONSTRAINT occurrence_receipt_fault CHECK (operation_id <> 'inject-receipt-failure'));
CREATE TABLE tei_mdp_occurrence_move_6091.edges (
  id text PRIMARY KEY, parent_id text NOT NULL CHECK (parent_id IN ('P-A','P-B','P-C')),
  child_id text NOT NULL, weight integer NOT NULL CHECK (weight >= 0),
  version bigint NOT NULL CHECK (version > 0));
INSERT INTO tei_mdp_occurrence_move_6091.edges VALUES
  ('E-1','P-A','C-1',3,1), ('E-2','P-A','C-1',4,1),
  ('E-3','P-B','C-2',5,1), ('E-4','P-C','C-1',2,1);
CREATE TABLE tei_mdp_occurrence_move_6091.occurrence_operations (
  operation_id text PRIMARY KEY
    REFERENCES tei_mdp_occurrence_move_6091.receipts (operation_id) DEFERRABLE INITIALLY DEFERRED,
  kind text NOT NULL CHECK (kind IN ('correction','move')),
  edge_id text NOT NULL, old_parent text NOT NULL, new_parent text NOT NULL,
  before_version bigint NOT NULL CHECK (before_version > 0),
  after_version bigint NOT NULL,
  CHECK (old_parent <> new_parent), CHECK (after_version = before_version + 1));
CREATE FUNCTION tei_mdp_occurrence_move_6091.lock_authority(
  p_application text, p_capability text, p_subject text, p_action text, p_resource text,
  p_source text, p_subject_link bigint, p_membership bigint, p_policy bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $f$
DECLARE v_source text; v_link bigint; v_m bigint; v_p bigint; v_e boolean;
BEGIN
  SELECT source, subject_link, membership, policy, enabled INTO v_source, v_link, v_m, v_p, v_e
  FROM tei_mdp_occurrence_move_6091.authority
  WHERE application=p_application AND capability=p_capability AND subject=p_subject
    AND action=p_action AND resource=p_resource FOR UPDATE;
  IF NOT FOUND THEN RETURN FALSE; END IF;
  RETURN v_e AND v_source=p_source AND v_link=p_subject_link AND v_m=p_membership AND v_p=p_policy;
END $f$;
CREATE FUNCTION tei_mdp_occurrence_move_6091.detail_digest(p_parent text)
RETURNS text LANGUAGE sql STABLE SET search_path = pg_catalog, pg_temp AS $f$
  SELECT md5(COALESCE(jsonb_agg(jsonb_build_array(id, child_id, weight, version)
    ORDER BY id)::text, '[]'))
  FROM tei_mdp_occurrence_move_6091.edges WHERE parent_id=p_parent
$f$;
CREATE FUNCTION tei_mdp_occurrence_move_6091.apply_owner_effect(
  p_application text, p_resource text, p_expected bigint, p_payload bytea, p_operation text)
RETURNS bigint LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $f$
DECLARE d jsonb; v_edge text; v_old text; v_new text; v_weight integer; v_version bigint;
        old_count bigint; old_weight bigint; new_count bigint; new_weight bigint;
        b_operation text; b_edge text; b_from text; b_to text; b_version bigint;
BEGIN
  d := convert_from(p_payload,'UTF8')::jsonb;
  v_edge := d->>'edgeId'; v_old := d->>'oldParent'; v_new := d->>'newParent';
  IF p_application IS DISTINCT FROM 'roster' OR p_resource IS NULL
     OR d->>'graph' IS DISTINCT FROM 'fixture-6091'
     OR d->>'kind' IS NULL OR d->>'kind' NOT IN ('correction','move')
     OR v_edge IS NULL OR v_old IS NULL OR v_new IS NULL OR v_old=v_new
     OR v_old NOT IN ('P-A','P-B','P-C') OR v_new NOT IN ('P-A','P-B','P-C')
     OR COALESCE(d->>'oldDigest','')='' OR COALESCE(d->>'newDigest','')=''
  THEN RETURN -2; END IF;
  -- Any resource other than the broad capability must be a bound permit.
  -- The trusted routine compares the checked Scope resource's binding to the
  -- operation ID, the payload tuple and the expected version; no subject or
  -- allow flag from the payload is trusted. The binding is checked BEFORE
  -- the resource CAS, so a permit issued for another version is a denial
  -- (not a retryable conflict) regardless of the edge's current version.
  IF p_resource <> 'school.edge.move' THEN
    SELECT bound_operation, bound_edge, bound_from, bound_to, bound_version
      INTO b_operation, b_edge, b_from, b_to, b_version
      FROM tei_mdp_occurrence_move_6091.authority
     WHERE application=p_application AND resource=p_resource AND bound_operation IS NOT NULL;
    IF NOT FOUND THEN RETURN -2; END IF;
    IF p_operation IS DISTINCT FROM b_operation OR v_edge IS DISTINCT FROM b_edge
       OR v_old IS DISTINCT FROM b_from OR v_new IS DISTINCT FROM b_to
       OR p_expected IS DISTINCT FROM b_version
    THEN RETURN -1; END IF;
  END IF;
  -- For this isolated fixture only: block writes to the entire edge table,
  -- including insertions that could otherwise invalidate the aggregate read.
  LOCK TABLE tei_mdp_occurrence_move_6091.edges IN SHARE ROW EXCLUSIVE MODE;
  SELECT weight, version INTO v_weight, v_version FROM tei_mdp_occurrence_move_6091.edges
  WHERE id=v_edge AND parent_id=v_old;
  IF NOT FOUND OR v_version<>p_expected THEN RETURN 0; END IF;
  IF tei_mdp_occurrence_move_6091.detail_digest(v_old) IS DISTINCT FROM d->>'oldDigest'
     OR tei_mdp_occurrence_move_6091.detail_digest(v_new) IS DISTINCT FROM d->>'newDigest'
  THEN RETURN 0; END IF;
  SELECT count(*), COALESCE(sum(weight),0) INTO old_count, old_weight
    FROM tei_mdp_occurrence_move_6091.edges WHERE parent_id=v_old AND id<>v_edge;
  SELECT count(*)+1, COALESCE(sum(weight),0)+v_weight INTO new_count, new_weight
    FROM tei_mdp_occurrence_move_6091.edges WHERE parent_id=v_new;
  -- Correction and move share these rules on purpose (conservative).
  IF old_count<1 OR new_count<1 OR old_weight>20 OR new_weight>20 THEN RETURN -1; END IF;
  UPDATE tei_mdp_occurrence_move_6091.edges SET parent_id=v_new, version=version+1
    WHERE id=v_edge AND parent_id=v_old AND version=p_expected;
  IF NOT FOUND THEN RETURN 0; END IF;
  -- Same transaction as the generic receipt; the deferred foreign key makes
  -- a detail without its receipt impossible to commit, and a failed receipt
  -- rolls the detail back with the edge write.
  INSERT INTO tei_mdp_occurrence_move_6091.occurrence_operations
    (operation_id, kind, edge_id, old_parent, new_parent, before_version, after_version)
    VALUES (p_operation, d->>'kind', v_edge, v_old, v_new, p_expected, p_expected+1);
  RETURN p_expected+1;
END $f$;
`

// Kind distinguishes a correction (the edge should have been under the new
// parent from the start) from a move (a business change of parent). They are
// deliberately ONE operation with one rule set, including weight<=20 for both.
// Withdrawal condition: if they are decided to be separate operations, split
// the routine and give each its own rules.
//
// Current decision, with its withdrawal condition: the detail records no
// effective date, so it cannot answer "under which parent was C-1 on day D".
// Reconsider when that question becomes a requirement.
type occurrenceMovePayload struct {
	Graph     string `json:"graph"`
	Kind      string `json:"kind"`
	EdgeID    string `json:"edgeId"`
	OldParent string `json:"oldParent"`
	NewParent string `json:"newParent"`
	OldDigest string `json:"oldDigest"`
	NewDigest string `json:"newDigest"`
}

type occurrenceMoveRow struct {
	ID, Parent, Child string
	Weight            int
	Version           int64
}

// First vertical slice: real provider, receipt and both set guards in the
// same transaction. No claim about generated DSL/Rule/Operation, per-parent
// authorization, concurrent isolation under production locking, or actual GUI.
func TestOccurrenceMoveWithBothSetGuardsAndReceipt(t *testing.T) {
	dsn := disposableDSN(t)
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	// Do not drop an existing schema on entry. Only clean up our own schema.
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+occurrenceMoveSchema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+occurrenceMoveSchema+" CASCADE"); err != nil {
			t.Errorf("cleanup fixture schema: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, occurrenceMoveDDL); err != nil {
		t.Fatal(err)
	}
	// SQL CHECK also accepts UNKNOWN; a partially bound permit must be rejected.
	_, err = pool.Exec(ctx, `INSERT INTO tei_mdp_occurrence_move_6091.authority VALUES
		('roster','school.edge.move','scoped-editor','execute','fixture-6091-incomplete-permit','mdp-authority',1,1,1,TRUE,
		 'permit/incomplete','E-2','P-A','P-B',NULL)`)
	var bindingErr *pgconn.PgError
	if !errors.As(err, &bindingErr) || bindingErr.Code != "23514" || bindingErr.ConstraintName != "authority_binding_complete" {
		t.Fatalf("incomplete permit: got %v, want authority_binding_complete check violation", err)
	}
	reader := independentReader(t, dsn)
	// The foreign key is deferred: an orphan detail can be inserted in
	// the transaction, but must not survive its commit.
	orphanTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer orphanTx.Rollback(ctx)
	if _, err := orphanTx.Exec(ctx, `INSERT INTO tei_mdp_occurrence_move_6091.occurrence_operations
		(operation_id, kind, edge_id, old_parent, new_parent, before_version, after_version)
		VALUES ('orphan-detail', 'move', 'E-2', 'P-A', 'P-B', 1, 2)`); err != nil {
		t.Fatalf("deferred foreign key rejected INSERT before commit: %v", err)
	}
	var orphanErr *pgconn.PgError
	if err := orphanTx.Commit(ctx); !errors.As(err, &orphanErr) ||
		orphanErr.Code != "23503" || orphanErr.ConstraintName != "occurrence_operations_operation_id_fkey" {
		t.Fatalf("orphan detail commit: got %v, want receipt foreign key violation", err)
	}
	var orphanCount int
	if err := reader.QueryRow(`SELECT count(*) FROM tei_mdp_occurrence_move_6091.occurrence_operations
		WHERE operation_id='orphan-detail'`).Scan(&orphanCount); err != nil || orphanCount != 0 {
		t.Fatalf("orphan detail after rejected commit: count=%d err=%v", orphanCount, err)
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, occurrenceMoveSchema)
	if err != nil {
		t.Fatal(err)
	}
	runner := effectcommit.Runner{Provider: provider}
	epochs := legacyauthorization.AuthorityEpochs{Source: "mdp-authority", SubjectLink: 1, Membership: 1, Policy: 1}
	grant := legacyauthorization.AuthorizationGrant{
		SubjectID: "legacy-editor", Action: "execute", Resource: "school.edge.move", Epochs: &epochs,
	}
	spec := submit.Spec{Application: "roster", Capability: "school.edge.move"}
	digest := func(parent string) string {
		t.Helper()
		var value string
		// Independent SQL over observed rows, not the owner's routine.
		err := reader.QueryRow(`SELECT md5(COALESCE(jsonb_agg(jsonb_build_array(id, child_id, weight, version)
			ORDER BY id)::text, '[]')) FROM tei_mdp_occurrence_move_6091.edges WHERE parent_id=$1`, parent).Scan(&value)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	assertState := func(want []occurrenceMoveRow, wantReceipts int) {
		t.Helper()
		rows, err := reader.Query(`SELECT id,parent_id,child_id,weight,version
			FROM tei_mdp_occurrence_move_6091.edges ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []occurrenceMoveRow
		for rows.Next() {
			var r occurrenceMoveRow
			if err := rows.Scan(&r.ID, &r.Parent, &r.Child, &r.Weight, &r.Version); err != nil {
				t.Fatal(err)
			}
			got = append(got, r)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("edges: got %+v, want %+v", got, want)
		}
		var count int
		if err := reader.QueryRow("SELECT count(*) FROM " + occurrenceMoveSchema + ".receipts").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != wantReceipts {
			t.Fatalf("receipt count=%d, want %d", count, wantReceipts)
		}
		// Observe one detail per receipt on this fixture's execution path.
		// The foreign key enforces detail -> receipt, not the reverse.
		// Denied, conflicting or rolled back requests leave neither behind.
		var details, paired int
		if err := reader.QueryRow(`SELECT (SELECT count(*) FROM tei_mdp_occurrence_move_6091.occurrence_operations),
			(SELECT count(*) FROM tei_mdp_occurrence_move_6091.receipts r
			   JOIN tei_mdp_occurrence_move_6091.occurrence_operations o USING (operation_id))`).Scan(&details, &paired); err != nil {
			t.Fatal(err)
		}
		if details != wantReceipts || paired != wantReceipts {
			t.Fatalf("operation details=%d paired=%d, want %d", details, paired, wantReceipts)
		}
	}
	// occurrenceDetail is read from the receipt's operation ID alone, through
	// the independent reader. It is the fixture's answer to "which edge moved
	// from where to where": the receipt's resource_version is the TARGET
	// version, i.e. the version of the edge named in the detail, not a version
	// of the capability-wide resource name in the receipt scope.
	type occurrenceDetail struct {
		Kind, Edge, From, To string
		Before, After        int64
	}
	detailOf := func(rec effectcommit.Receipt) occurrenceDetail {
		t.Helper()
		var d occurrenceDetail
		var receiptVersion int64
		err := reader.QueryRow(`SELECT o.kind, o.edge_id, o.old_parent, o.new_parent, o.before_version,
			o.after_version, r.resource_version
			FROM tei_mdp_occurrence_move_6091.receipts r
			JOIN tei_mdp_occurrence_move_6091.occurrence_operations o USING (operation_id)
			WHERE r.operation_id=$1`, rec.OperationID).Scan(&d.Kind, &d.Edge, &d.From, &d.To, &d.Before, &d.After, &receiptVersion)
		if err != nil {
			t.Fatalf("detail of receipt %q: %v", rec.OperationID, err)
		}
		if receiptVersion != d.After || uint64(d.After) != rec.ResourceVersion {
			t.Fatalf("receipt %q version stored=%d returned=%d, detail after=%d",
				rec.OperationID, receiptVersion, rec.ResourceVersion, d.After)
		}
		return d
	}
	request := func(id string, p occurrenceMovePayload) effectcommit.Request {
		t.Helper()
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		req, err := submit.RequestFromGrant(spec, grant, submit.Intent{OperationID: id, ExpectedVersion: 1, Payload: b})
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	before := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-A", "C-1", 4, 1},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	after := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-B", "C-1", 4, 2},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	assertState(before, 0)
	p := occurrenceMovePayload{"fixture-6091", "move", "E-2", "P-A", "P-B", digest("P-A"), digest("P-B")}
	for _, stale := range []occurrenceMovePayload{
		{p.Graph, p.Kind, p.EdgeID, p.OldParent, p.NewParent, "stale", p.NewDigest},
		{p.Graph, p.Kind, p.EdgeID, p.OldParent, p.NewParent, p.OldDigest, "stale"},
	} {
		got, err := runner.Execute(ctx, request("stale/"+stale.OldDigest+"/"+stale.NewDigest, stale), grant)
		if err != nil || got.Status != effectcommit.StatusConflict {
			t.Fatalf("stale set status=%s err=%v", got.Status, err)
		}
		assertState(before, 0)
	}
	// Moving the only occurrence of P-C would violate the source rule.
	sourceRefusal := occurrenceMovePayload{"fixture-6091", "move", "E-4", "P-C", "P-A", digest("P-C"), digest("P-A")}
	denied, err := runner.Execute(ctx, request("source-rule-refusal", sourceRefusal), grant)
	if err != nil || denied.Status != effectcommit.StatusDenied {
		t.Fatalf("source minimum refusal status=%s err=%v", denied.Status, err)
	}
	assertState(before, 0)
	// A related-only change can invalidate the rule without changing E-2.
	if _, err := pool.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.edges
		SET weight=18,version=2 WHERE id='E-3'`); err != nil {
		t.Fatal(err)
	}
	changed := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-A", "C-1", 4, 1},
		{"E-3", "P-B", "C-2", 18, 2}, {"E-4", "P-C", "C-1", 2, 1},
	}
	got, err := runner.Execute(ctx, request("related-change", p), grant)
	if err != nil || got.Status != effectcommit.StatusConflict {
		t.Fatalf("related-only change status=%s err=%v", got.Status, err)
	}
	assertState(changed, 0)
	fresh := p
	fresh.NewDigest = digest("P-B")
	got, err = runner.Execute(ctx, request("rule-refusal", fresh), grant)
	if err != nil || got.Status != effectcommit.StatusDenied {
		t.Fatalf("capacity refusal status=%s err=%v", got.Status, err)
	}
	assertState(changed, 0)
	// The same capacity rule refuses a correction: one rule set for both kinds.
	correction := fresh
	correction.Kind = "correction"
	got, err = runner.Execute(ctx, request("rule-refusal-correction", correction), grant)
	if err != nil || got.Status != effectcommit.StatusDenied {
		t.Fatalf("capacity refusal of a correction status=%s err=%v", got.Status, err)
	}
	assertState(changed, 0)
	// An unknown kind is invalid owner input, not a third operation.
	unknownKind := fresh
	unknownKind.Kind = "transfer"
	got, err = runner.Execute(ctx, request("unknown-kind", unknownKind), grant)
	if !errors.Is(err, effectcommit.ErrInvalidRequest) || got.Status == effectcommit.StatusCommitted {
		t.Fatalf("unknown kind status=%s err=%v", got.Status, err)
	}
	assertState(changed, 0)
	// Restore fixture values explicitly, for a separate positive request.
	// This fixture reset is NOT an assertion that a digest detects ABA.
	if _, err := pool.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.edges
		SET weight=5,version=1 WHERE id='E-3'`); err != nil {
		t.Fatal(err)
	}
	p.NewDigest = digest("P-B")
	assertState(before, 0)

	// Hold an actual overlapping transaction on an otherwise unrelated edge.
	// The conservative table lock in the owner routine must wait for it.
	// A bounded server-side lock timeout avoids timing-based success criteria.
	blocker, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(ctx)
	if _, err := blocker.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.edges
		SET weight=6 WHERE id='E-3'`); err != nil {
		t.Fatal(err)
	}
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "1000ms"
	waitPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(waitPool.Close)
	waitProvider, err := effectpostgres.NewWithTrustedOwnerRoutine(waitPool, occurrenceMoveSchema)
	if err != nil {
		t.Fatal(err)
	}
	waitRunner := effectcommit.Runner{Provider: waitProvider}
	locked, err := waitRunner.Execute(ctx, request("overlapping-writer", p), grant)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" ||
		locked.Status == effectcommit.StatusCommitted || locked.Status == effectcommit.StatusReplayed {
		t.Fatalf("overlapping writer status=%s err=%v, want lock timeout", locked.Status, err)
	}
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	assertState(before, 0)

	// Inject a failure at receipt insertion, after the owner routine's UPDATE.
	// The existing Runner must roll back the edge write as well, and the
	// operation detail written in the same routine (assertState counts it).
	faultReq := request("inject-receipt-failure", p)
	fault, err := runner.Execute(ctx, faultReq, grant)
	pgErr = nil
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" ||
		pgErr.ConstraintName != "occurrence_receipt_fault" ||
		fault.Status == effectcommit.StatusCommitted || fault.Status == effectcommit.StatusReplayed {
		t.Fatalf("receipt fault status=%s err=%v", fault.Status, err)
	}
	assertState(before, 0)
	if result, err := runner.Lookup(ctx, faultReq, grant); err != nil || result.Status != effectcommit.StatusNotRecorded {
		t.Fatalf("lookup after receipt fault=%+v err=%v", result, err)
	}
	assertState(before, 0)

	req := request("move-E-2", p)
	got, err = runner.Execute(ctx, req, grant)
	if err != nil || got.Status != effectcommit.StatusCommitted {
		t.Fatalf("move status=%s err=%v", got.Status, err)
	}
	assertState(after, 1)
	moveReceipt := got.Receipt
	var receiptID string
	var receiptVersion int64
	if err := reader.QueryRow("SELECT operation_id,resource_version FROM "+occurrenceMoveSchema+".receipts").Scan(&receiptID, &receiptVersion); err != nil {
		t.Fatal(err)
	}
	if receiptID != "move-E-2" || receiptVersion != 2 {
		t.Fatalf("receipt identity/version=%s/%d", receiptID, receiptVersion)
	}
	got, err = runner.Execute(ctx, req, grant)
	if err != nil || got.Status != effectcommit.StatusReplayed {
		t.Fatalf("replay status=%s err=%v", got.Status, err)
	}
	assertState(after, 1)
	if lookup := submit.ClassifyLookup(runner.Lookup(ctx, req, grant)); lookup.Disposition != submit.Replayed {
		t.Fatalf("lookup=%+v", lookup)
	}
	assertState(after, 1)
	p.NewParent = "P-C"
	p.NewDigest = digest("P-C")
	got, err = runner.Execute(ctx, request("move-E-2", p), grant)
	if err != nil || got.Status != effectcommit.StatusConflict {
		t.Fatalf("same ID changed content status=%s err=%v", got.Status, err)
	}
	assertState(after, 1)

	// Revocation/epoch change happens in the actual authority table. The
	// Runner must check the current scope grant even for replay and Lookup.
	// This is capability-scope authorization, NOT per-parent authorization.
	if _, err := pool.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.authority
		SET policy=2 WHERE capability='school.edge.move'`); err != nil {
		t.Fatal(err)
	}
	for _, replay := range []bool{true, false} {
		var result effectcommit.Result
		var err error
		if replay {
			result, err = runner.Execute(ctx, req, grant)
		} else {
			result, err = runner.Lookup(ctx, req, grant)
		}
		if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
			t.Fatalf("old grant (replay=%v) status=%s receipt=%+v err=%v", replay, result.Status, result.Receipt, err)
		}
		assertState(after, 1)
	}
	// A separately issued grant for the current epoch can observe the original
	// receipt; this is a fixture grant, not a real IdP/AuthZ issuance test.
	currentEpochs := epochs
	currentEpochs.Policy = 2
	currentGrant := grant
	currentGrant.Epochs = &currentEpochs
	result, err := runner.Lookup(ctx, req, currentGrant)
	if err != nil || result.Status != effectcommit.StatusReplayed || result.Receipt.OperationID != "move-E-2" {
		t.Fatalf("current grant lookup=%+v err=%v", result, err)
	}
	assertState(after, 1)

	// A genuinely different operation moves E-2 back, using the new version
	// and both current digests. Reuse the existing response-loss wrapper from
	// case 3: the physical Commit succeeds, but its acknowledgement is lost.
	back := occurrenceMovePayload{"fixture-6091", "move", "E-2", "P-B", "P-A", digest("P-B"), digest("P-A")}
	payload, err := json.Marshal(back)
	if err != nil {
		t.Fatal(err)
	}
	backReq, err := submit.RequestFromGrant(spec, currentGrant, submit.Intent{
		OperationID: "move-E-2-back", ExpectedVersion: 2, Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	lostRunner := effectcommit.Runner{Provider: ackLossProvider{inner: provider}}
	lost, err := lostRunner.Execute(ctx, backReq, currentGrant)
	var uncertain *effectcommit.CommitUncertainError
	if !errors.As(err, &uncertain) || submit.Classify(lost, err).Disposition != submit.Uncertain ||
		!uncertain.HasEffectUnknown() || lost.Receipt.OperationID != "" {
		t.Fatalf("lost acknowledgement status=%s receipt=%+v err=%v", lost.Status, lost.Receipt, err)
	}
	backState := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-A", "C-1", 4, 3},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	assertState(backState, 2)
	// The independent read establishes the fixture truth, not what the caller
	// can assume. Recovery is a read-only Lookup using the original bytes and ID.
	recovered, err := runner.Lookup(ctx, backReq, currentGrant)
	if err != nil || recovered.Status != effectcommit.StatusReplayed ||
		recovered.Receipt.OperationID != "move-E-2-back" || recovered.Receipt.ResourceVersion != 3 {
		t.Fatalf("recovery=%+v err=%v", recovered, err)
	}
	assertState(backState, 2)
	// The same ID with altered content must not disclose the original receipt.
	altered := backReq
	altered.Payload = append([]byte(nil), backReq.Payload...)
	altered.Payload = append(altered.Payload, ' ')
	conflict, err := runner.Lookup(ctx, altered, currentGrant)
	if err != nil || conflict.Status != effectcommit.StatusConflict || conflict.Receipt.OperationID != "" {
		t.Fatalf("altered lookup=%+v err=%v", conflict, err)
	}
	assertState(backState, 2)
	// Deliberately exercise response loss in the read-only replay branch too:
	// the caller still receives uncertainty even though no new write occurred.
	lostReplay, err := lostRunner.Execute(ctx, backReq, currentGrant)
	uncertain = nil
	if !errors.As(err, &uncertain) || submit.Classify(lostReplay, err).Disposition != submit.Uncertain {
		t.Fatalf("lost replay acknowledgement=%+v err=%v", lostReplay, err)
	}
	assertState(backState, 2)
	again, err := runner.Lookup(ctx, backReq, currentGrant)
	if err != nil || again.Status != effectcommit.StatusReplayed || again.Receipt != recovered.Receipt {
		t.Fatalf("recovery after replay loss=%+v err=%v", again, err)
	}
	assertState(backState, 2)

	// Bound-permit reference: a distinct fixture subject has only opaque,
	// bound resources. The broad legacy scope is deliberately not granted to
	// this subject. This models an already resolved grant, not the evaluation
	// of the underlying source and destination permissions or real issuance.
	//
	// Business example: E-2 was registered under P-A by mistake at v1, and a
	// permit to correct E-2 P-A -> P-B was issued for v1 (fixture row
	// "fixture-6091-permit-e2-v1"). Meanwhile E-2 went v1 -> v2 -> v3 through
	// the legacy editor above, so the v1 permit must not apply to v3.
	scopedRequest := func(id string, p occurrenceMovePayload, version uint64, g legacyauthorization.AuthorizationGrant) effectcommit.Request {
		t.Helper()
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		r, err := submit.RequestFromGrant(spec, g, submit.Intent{OperationID: id, ExpectedVersion: version, Payload: b})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	scoped := occurrenceMovePayload{"fixture-6091", "correction", "E-2", "P-A", "P-B", digest("P-A"), digest("P-B")}
	v1Grant := currentGrant
	v1Grant.SubjectID = "scoped-editor"
	v1Grant.Resource = "fixture-6091-permit-e2-v1"
	// The v1 permit's own operation ID and tuple at the current version v3:
	// denied by the bound version, and nothing is recorded.
	result, err = runner.Execute(ctx, scopedRequest("permit/e2-a-b-v1", scoped, 3, v1Grant), v1Grant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("v1 permit used at v3=%+v err=%v", result, err)
	}
	assertState(backState, 2)
	// Claiming the permit's version v1 does not help either: the binding
	// matches but the edge CAS does not, and nothing is recorded.
	result, err = runner.Execute(ctx, scopedRequest("permit/e2-a-b-v1", scoped, 1, v1Grant), v1Grant)
	if err != nil || result.Status != effectcommit.StatusConflict || result.Receipt.OperationID != "" {
		t.Fatalf("v1 permit claiming v1 at v3=%+v err=%v", result, err)
	}
	assertState(backState, 2)

	// A new permit is issued for the current state: E-2 P-A -> P-B at v3,
	// under the operation ID "scope/exact". Fixture issuance, not a real IdP.
	if _, err := pool.Exec(ctx, `INSERT INTO tei_mdp_occurrence_move_6091.authority VALUES
		('roster','school.edge.move','scoped-editor','execute','fixture-6091-permit-e2-v3',
		 'mdp-authority',1,1,2,TRUE,'scope/exact','E-2','P-A','P-B',3)`); err != nil {
		t.Fatal(err)
	}
	scopedGrant := currentGrant
	scopedGrant.SubjectID = "scoped-editor"
	scopedGrant.Resource = "fixture-6091-permit-e2-v3"
	// Each substitution differs from the permit in exactly one bound element
	// and keeps the permit's operation ID unless the ID is what differs. At
	// least the destination and parallel-edge substitutions are valid moves by
	// the fixture rules, so a generic rule refusal cannot explain their denial.
	for _, tc := range []struct {
		name string
		id   string
		p    occurrenceMovePayload
		v    uint64
	}{
		{"different-destination", "scope/exact", occurrenceMovePayload{scoped.Graph, scoped.Kind, scoped.EdgeID, "P-A", "P-C", digest("P-A"), digest("P-C")}, 3},
		{"parallel-edge", "scope/exact", occurrenceMovePayload{scoped.Graph, scoped.Kind, "E-1", "P-A", "P-B", digest("P-A"), digest("P-B")}, 3},
		{"different-source", "scope/exact", occurrenceMovePayload{scoped.Graph, scoped.Kind, scoped.EdgeID, "P-C", "P-B", digest("P-C"), digest("P-B")}, 3},
		{"different-version", "scope/exact", scoped, 2},
		{"different-operation-id", "scope/other-id", scoped, 3},
	} {
		r := scopedRequest(tc.id, tc.p, tc.v, scopedGrant)
		result, err := runner.Execute(ctx, r, scopedGrant)
		if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
			t.Fatalf("permit substitution %s: %+v err=%v", tc.name, result, err)
		}
		assertState(backState, 2)
	}
	// A claimed broad resource is not an authority row for this subject.
	broad := scopedGrant
	broad.Resource = "school.edge.move"
	broadReq := scopedRequest("scope/exact", scoped, 3, broad)
	result, err = runner.Execute(ctx, broadReq, broad)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("broad scope=%+v err=%v", result, err)
	}
	assertState(backState, 2)
	// A missing combined grant fails closed; no inference from a single
	// parent permission is implemented or asserted here.
	noGrant := scopedGrant
	noGrant.SubjectID = "no-combined-grant"
	noGrantReq := scopedRequest("scope/exact", scoped, 3, noGrant)
	result, err = runner.Execute(ctx, noGrantReq, noGrant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("missing combined grant=%+v err=%v", result, err)
	}
	assertState(backState, 2)

	exact := scopedRequest("scope/exact", scoped, 3, scopedGrant)
	result, err = runner.Execute(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusCommitted || result.Receipt.ResourceVersion != 4 {
		t.Fatalf("exact permit=%+v err=%v", result, err)
	}
	exactReceipt := result.Receipt
	scopedAfter := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-B", "C-1", 4, 4},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	assertState(scopedAfter, 3)
	// The same operation ID with identical bytes only replays the receipt.
	result, err = runner.Execute(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusReplayed || result.Receipt.OperationID != "scope/exact" ||
		result.Receipt.ResourceVersion != 4 {
		t.Fatalf("exact permit replay=%+v err=%v", result, err)
	}
	assertState(scopedAfter, 3)
	result, err = runner.Lookup(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusReplayed || result.Receipt.OperationID != "scope/exact" {
		t.Fatalf("exact permit lookup=%+v err=%v", result, err)
	}

	// The legacy editor legitimately moves E-2 back (v4 -> v5). The same
	// permit must now be exhausted: the old "permit stays and the same tuple
	// passes again" outcome is replaced by a denial or a receipt conflict.
	againBack := occurrenceMovePayload{"fixture-6091", "move", "E-2", "P-B", "P-A", digest("P-B"), digest("P-A")}
	result, err = runner.Execute(ctx, scopedRequest("move-E-2-back-again", againBack, 4, currentGrant), currentGrant)
	if err != nil || result.Status != effectcommit.StatusCommitted || result.Receipt.ResourceVersion != 5 {
		t.Fatalf("legacy move back again=%+v err=%v", result, err)
	}
	againReceipt := result.Receipt
	reusedState := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-A", "C-1", 4, 5},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	assertState(reusedState, 4)
	reuse := occurrenceMovePayload{"fixture-6091", "correction", "E-2", "P-A", "P-B", digest("P-A"), digest("P-B")}
	// A fresh operation ID at the current version: denied by the binding.
	result, err = runner.Execute(ctx, scopedRequest("scope/second-use", reuse, 5, scopedGrant), scopedGrant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("second use with new ID=%+v err=%v", result, err)
	}
	assertState(reusedState, 4)
	// The permit's own operation ID at the current version: the recorded
	// receipt for that ID differs, so it conflicts and discloses nothing.
	result, err = runner.Execute(ctx, scopedRequest("scope/exact", reuse, 5, scopedGrant), scopedGrant)
	if err != nil || result.Status != effectcommit.StatusConflict || result.Receipt.OperationID != "" {
		t.Fatalf("second use with permit ID=%+v err=%v", result, err)
	}
	assertState(reusedState, 4)

	// Revocation removes this subject's current permission to read its old
	// receipt, without undoing a committed effect or disclosing the record.
	if _, err := pool.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.authority
		SET enabled=FALSE WHERE subject='scoped-editor' AND resource='fixture-6091-permit-e2-v3'`); err != nil {
		t.Fatal(err)
	}
	result, err = runner.Lookup(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("revoked exact permit lookup=%+v err=%v", result, err)
	}
	assertState(reusedState, 4)

	// From each receipt alone, the detail tells which edge moved from where to
	// where, of which kind, and between which edge versions. The expected
	// history is written by hand from the business steps above, not read back
	// from the routine. The recovered receipt stands for the ack-lost move.
	for _, tc := range []struct {
		receipt effectcommit.Receipt
		want    occurrenceDetail
	}{
		{moveReceipt, occurrenceDetail{"move", "E-2", "P-A", "P-B", 1, 2}},
		{recovered.Receipt, occurrenceDetail{"move", "E-2", "P-B", "P-A", 2, 3}},
		{exactReceipt, occurrenceDetail{"correction", "E-2", "P-A", "P-B", 3, 4}},
		{againReceipt, occurrenceDetail{"move", "E-2", "P-B", "P-A", 4, 5}},
	} {
		if got := detailOf(tc.receipt); got != tc.want {
			t.Fatalf("detail of receipt %q: got %+v, want %+v", tc.receipt.OperationID, got, tc.want)
		}
	}
}
