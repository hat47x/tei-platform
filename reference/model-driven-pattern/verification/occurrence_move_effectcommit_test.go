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

const occurrenceMoveDDL = `
CREATE TABLE tei_mdp_occurrence_move_6091.authority (
  application text NOT NULL, capability text NOT NULL, subject text NOT NULL,
  action text NOT NULL, resource text NOT NULL, source text NOT NULL,
  subject_link bigint NOT NULL, membership bigint NOT NULL, policy bigint NOT NULL,
  enabled boolean NOT NULL,
  PRIMARY KEY (application, capability, subject, action, resource));
INSERT INTO tei_mdp_occurrence_move_6091.authority VALUES
  ('roster','school.edge.move','legacy-editor','execute','school.edge.move','mdp-authority',1,1,1,TRUE),
  ('roster','school.edge.move','scoped-editor','execute','fixture-6091-move-e2-a-b','mdp-authority',1,1,1,TRUE);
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
BEGIN
  d := convert_from(p_payload,'UTF8')::jsonb;
  v_edge := d->>'edgeId'; v_old := d->>'oldParent'; v_new := d->>'newParent';
  IF p_application IS DISTINCT FROM 'roster'
     OR p_resource IS NULL OR p_resource NOT IN ('school.edge.move','fixture-6091-move-e2-a-b')
     OR d->>'graph' IS DISTINCT FROM 'fixture-6091'
     OR v_edge IS NULL OR v_old IS NULL OR v_new IS NULL OR v_old=v_new
     OR v_old NOT IN ('P-A','P-B','P-C') OR v_new NOT IN ('P-A','P-B','P-C')
     OR COALESCE(d->>'oldDigest','')='' OR COALESCE(d->>'newDigest','')=''
  THEN RETURN -2; END IF;
  -- The second, opaque resource is granted for one explicit tuple only.
  -- It is a fixed fixture mapping, not a general resource naming scheme.
  -- The trusted routine compares the checked Scope resource to the payload;
  -- no subject or allow flag from the payload is trusted.
  IF p_resource = 'fixture-6091-move-e2-a-b' AND
     (v_edge IS DISTINCT FROM 'E-2' OR v_old IS DISTINCT FROM 'P-A' OR v_new IS DISTINCT FROM 'P-B')
  THEN RETURN -1; END IF;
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
  IF old_count<1 OR new_count<1 OR old_weight>20 OR new_weight>20 THEN RETURN -1; END IF;
  UPDATE tei_mdp_occurrence_move_6091.edges SET parent_id=v_new, version=version+1
    WHERE id=v_edge AND parent_id=v_old AND version=p_expected;
  IF NOT FOUND THEN RETURN 0; END IF;
  RETURN p_expected+1;
END $f$;
`

type occurrenceMovePayload struct {
	Graph     string `json:"graph"`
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
	reader := independentReader(t, dsn)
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
	p := occurrenceMovePayload{"fixture-6091", "E-2", "P-A", "P-B", digest("P-A"), digest("P-B")}
	for _, stale := range []occurrenceMovePayload{
		{p.Graph, p.EdgeID, p.OldParent, p.NewParent, "stale", p.NewDigest},
		{p.Graph, p.EdgeID, p.OldParent, p.NewParent, p.OldDigest, "stale"},
	} {
		got, err := runner.Execute(ctx, request("stale/"+stale.OldDigest+"/"+stale.NewDigest, stale), grant)
		if err != nil || got.Status != effectcommit.StatusConflict {
			t.Fatalf("stale set status=%s err=%v", got.Status, err)
		}
		assertState(before, 0)
	}
	// Moving the only occurrence of P-C would violate the source rule.
	sourceRefusal := occurrenceMovePayload{"fixture-6091", "E-4", "P-C", "P-A", digest("P-C"), digest("P-A")}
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
	// The existing Runner must roll back the edge write as well.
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
	back := occurrenceMovePayload{"fixture-6091", "E-2", "P-B", "P-A", digest("P-B"), digest("P-A")}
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

	// Target-bound authorization reference: a distinct fixture subject has
	// only the exact opaque resource for E-2, P-A -> P-B. The broad legacy
	// scope is deliberately not granted to this subject.
	// This models an already resolved grant, not the evaluation of the
	// underlying source and destination permissions or real grant issuance.
	scopedGrant := currentGrant
	scopedGrant.SubjectID = "scoped-editor"
	scopedGrant.Resource = "fixture-6091-move-e2-a-b"
	scoped := occurrenceMovePayload{"fixture-6091", "E-2", "P-A", "P-B", digest("P-A"), digest("P-B")}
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
	// All substitutions have the same authorized resource. At least the
	// destination substitution and parallel-edge substitution are valid
	// moves by the fixture rules, so a generic rule refusal cannot explain
	// their denial. The current edge version is supplied for each.
	for _, tc := range []struct {
		name string
		p    occurrenceMovePayload
		v    uint64
	}{
		{"different-destination", occurrenceMovePayload{scoped.Graph, scoped.EdgeID, "P-A", "P-C", digest("P-A"), digest("P-C")}, 3},
		{"parallel-edge", occurrenceMovePayload{scoped.Graph, "E-1", "P-A", "P-B", digest("P-A"), digest("P-B")}, 1},
		{"different-source", occurrenceMovePayload{scoped.Graph, scoped.EdgeID, "P-C", "P-B", digest("P-C"), digest("P-B")}, 3},
	} {
		r := scopedRequest("scope/"+tc.name, tc.p, tc.v, scopedGrant)
		result, err := runner.Execute(ctx, r, scopedGrant)
		if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
			t.Fatalf("scope substitution %s: %+v err=%v", tc.name, result, err)
		}
		assertState(backState, 2)
	}
	// A claimed broad resource is not an authority row for this subject.
	broad := scopedGrant
	broad.Resource = "school.edge.move"
	broadReq := scopedRequest("scope/broad", scoped, 3, broad)
	result, err = runner.Execute(ctx, broadReq, broad)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("broad scope=%+v err=%v", result, err)
	}
	assertState(backState, 2)
	// A missing combined grant fails closed; no inference from a single
	// parent permission is implemented or asserted here.
	noGrant := scopedGrant
	noGrant.SubjectID = "no-combined-grant"
	noGrantReq := scopedRequest("scope/no-combined", scoped, 3, noGrant)
	result, err = runner.Execute(ctx, noGrantReq, noGrant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("missing combined grant=%+v err=%v", result, err)
	}
	assertState(backState, 2)

	exact := scopedRequest("scope/exact", scoped, 3, scopedGrant)
	result, err = runner.Execute(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusCommitted || result.Receipt.ResourceVersion != 4 {
		t.Fatalf("exact scope=%+v err=%v", result, err)
	}
	scopedAfter := []occurrenceMoveRow{
		{"E-1", "P-A", "C-1", 3, 1}, {"E-2", "P-B", "C-1", 4, 4},
		{"E-3", "P-B", "C-2", 5, 1}, {"E-4", "P-C", "C-1", 2, 1},
	}
	assertState(scopedAfter, 3)
	result, err = runner.Lookup(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusReplayed || result.Receipt.OperationID != "scope/exact" {
		t.Fatalf("exact scope lookup=%+v err=%v", result, err)
	}
	// Revocation removes this subject's current permission to read its old
	// receipt, without undoing a committed effect or disclosing the record.
	if _, err := pool.Exec(ctx, `UPDATE tei_mdp_occurrence_move_6091.authority
		SET enabled=FALSE WHERE subject='scoped-editor' AND resource='fixture-6091-move-e2-a-b'`); err != nil {
		t.Fatal(err)
	}
	result, err = runner.Lookup(ctx, exact, scopedGrant)
	if err != nil || result.Status != effectcommit.StatusDenied || result.Receipt.OperationID != "" {
		t.Fatalf("revoked exact scope lookup=%+v err=%v", result, err)
	}
	assertState(scopedAfter, 3)
}
