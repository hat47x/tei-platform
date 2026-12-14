package mdpverify

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
)

// This file is case 6: the header+detail save of case 5, but through the
// existing effectcommit Runner so the operation carries an OperationID, a
// receipt and a Lookup. Case 5 showed the transaction boundary; this case shows
// that the same boundary can also answer "did this already happen?", which is
// what a retry after a lost answer needs.
//
// The route stays handwritten for the same reason: no standard derivation
// produces a detail-set replacement. What becomes declarative is the identity and
// the confirmed result, not the SQL.

const aggregateEffectSchema = "tei_mdp_aggregate"

// aggregateSchemaDDL installs the reference effectcommit schema for the aggregate
// save: authority, receipts, and one trusted-owner routine whose body performs the
// header expected-state comparison and the detail replacement in the same
// transaction. Test-only DDL: a deployment installs its own.
func aggregateSchemaDDL() string {
	s := aggregateEffectSchema
	return `
CREATE SCHEMA IF NOT EXISTS ` + s + `;
DROP TABLE IF EXISTS ` + s + `.receipts;
DROP TABLE IF EXISTS ` + s + `.authority;
CREATE TABLE ` + s + `.authority (
  application text NOT NULL, capability text NOT NULL, subject text NOT NULL, action text NOT NULL,
  resource text NOT NULL, source text NOT NULL, subject_link bigint NOT NULL, membership bigint NOT NULL,
  policy bigint NOT NULL, enabled boolean NOT NULL,
  PRIMARY KEY (application, capability, subject, action, resource));
INSERT INTO ` + s + `.authority VALUES
  ('roster','school.enrollment.save_all','legacy-editor','execute','school.enrollment.save_all','mdp-authority',1,1,1,TRUE);
CREATE TABLE ` + s + `.receipts (
  operation_id text PRIMARY KEY, application text NOT NULL, capability text NOT NULL, subject text NOT NULL,
  action text NOT NULL, resource text NOT NULL, request_hash text NOT NULL, resource_version bigint NOT NULL);
CREATE OR REPLACE FUNCTION ` + s + `.lock_authority(
  p_application text, p_capability text, p_subject text, p_action text, p_resource text,
  p_source text, p_subject_link bigint, p_membership bigint, p_policy bigint)
RETURNS boolean LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $f$
DECLARE v_source text; v_link bigint; v_m bigint; v_p bigint; v_e boolean;
BEGIN
  SELECT source, subject_link, membership, policy, enabled INTO v_source, v_link, v_m, v_p, v_e
    FROM ` + s + `.authority
   WHERE application=p_application AND capability=p_capability AND subject=p_subject
     AND action=p_action AND resource=p_resource
   FOR UPDATE;
  IF NOT FOUND THEN RETURN FALSE; END IF;
  RETURN v_e AND v_source=p_source AND v_link=p_subject_link AND v_m=p_membership AND v_p=p_policy;
END $f$;
CREATE OR REPLACE FUNCTION ` + s + `.apply_owner_effect(
  p_application text, p_resource text, p_expected bigint, p_payload bytea, p_operation text)
RETURNS bigint LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $f$
DECLARE v_doc jsonb; v_course bigint; v_name text;
  v_current_digest text; v_expected_name text; v_rows jsonb; v_row jsonb;
BEGIN
  BEGIN
    v_doc := convert_from(p_payload,'UTF8')::jsonb;
    v_course := (v_doc->>'courseId')::bigint;
    v_name := v_doc->>'newName';
    v_expected_name := v_doc->>'expectedName';
    v_rows := v_doc->'enrollments';
  EXCEPTION WHEN others THEN RETURN -2;
  END;
  IF v_course IS NULL OR v_name IS NULL OR v_expected_name IS NULL OR v_rows IS NULL THEN RETURN -2; END IF;
  IF p_expected <> 0 THEN RETURN 0; END IF;
  UPDATE public.school_courses SET course_name = v_name
    WHERE course_id = v_course AND course_name = v_expected_name;
  IF NOT FOUND THEN RETURN -1; END IF;
  IF COALESCE(v_doc->>'expectedDetailDigest', '') <> '' THEN
    SELECT COALESCE(md5(string_agg(t.row_text, '|' ORDER BY t.student_id, t.enrollment_id)), 'empty')
      INTO v_current_digest
      FROM (SELECT enrollment_id, student_id,
                   enrollment_id::text || ':' || student_id::text || ':' || grade::text || ':' || status AS row_text
              FROM public.school_enrollments WHERE course_id = v_course
              FOR UPDATE) AS t;
    IF v_current_digest <> v_doc->>'expectedDetailDigest' THEN
      RETURN 0;
    END IF;
  END IF;
  DELETE FROM public.school_enrollments WHERE course_id = v_course;
  FOR v_row IN SELECT * FROM jsonb_array_elements(v_rows) LOOP
    INSERT INTO public.school_enrollments (enrollment_id, course_id, student_id, grade, status)
      VALUES ((v_row->>'enrollmentId')::bigint, v_course, (v_row->>'studentId')::bigint,
              (v_row->>'grade')::numeric, v_row->>'status');
  END LOOP;
  RETURN 1;
END $f$;`
}

// aggregateIntent is the typed request of one aggregate save, plus the identity
// the operation is given. The OperationID is derived from the business key and
// the content, so a retry after a lost answer reuses it instead of starting a
// second operation.
func aggregateIntent(request saveEnrollmentsRequest) (submit.Intent, error) {
	payload, err := aggregatePayload(request)
	if err != nil {
		return submit.Intent{}, err
	}
	return submit.Intent{
		OperationID:     request.operationID(),
		ExpectedVersion: 0,
		Payload:         payload,
	}, nil
}

func aggregatePayload(request saveEnrollmentsRequest) ([]byte, error) {
	type row struct {
		EnrollmentID int64  `json:"enrollmentId"`
		StudentID    int64  `json:"studentId"`
		Grade        string `json:"grade"`
		Status       string `json:"status"`
	}
	rows := make([]row, 0, len(request.Enrollments))
	for _, item := range request.Enrollments {
		rows = append(rows, row{item.EnrollmentID, item.StudentID, item.Grade, item.Status})
	}
	return json.Marshal(struct {
		CourseID     int64  `json:"courseId"`
		ExpectedName string `json:"expectedName"`
		NewName      string `json:"newName"`
		// ExpectedDetailDigest carries the digest the caller read, so the owner's
		// routine can compare the set it is about to replace. Empty means the
		// capability declares no digest guard for this save.
		ExpectedDetailDigest string `json:"expectedDetailDigest,omitempty"`
		Enrollments          []row  `json:"enrollments"`
	}{request.CourseID, request.ExpectedName, request.NewName, request.ExpectedDetailDigest, rows})
}

var aggregateSpec = submit.Spec{Application: "roster", Capability: "school.enrollment.save_all"}

// aggregateAdapter connects the aggregate save to effectcommit.Runner. The
// business body is the trusted-owner routine; the Runner supplies the authority
// check, the receipt, the operation identity and the commit order.
type aggregateAdapter struct {
	world  ir.World
	runner effectcommit.Runner
	grant  legacyauthorization.AuthorizationGrant
	status *sql.DB
}

func (a *aggregateAdapter) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	request, ok := input.(saveEnrollmentsRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.enrollment.save_all needs the typed saveEnrollmentsRequest envelope")
	}
	intent, err := aggregateIntent(request)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	req, err := submit.RequestFromGrant(aggregateSpec, a.grant, intent)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	result, err := a.runner.Execute(ctx, req, a.grant)
	switch submit.Classify(result, err).Disposition {
	case submit.Committed:
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "saved",
			Payload:    map[string]any{"courseId": request.CourseID, "operationId": intent.OperationID},
		}, nil
	case submit.Replayed:
		// The same OperationID already committed. This call performed no write,
		// so the detail set is the one the first call left.
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "saved",
			Payload:    map[string]any{"courseId": request.CourseID, "operationId": intent.OperationID, "replayed": true},
		}, nil
	case submit.NotCommitted:
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "conflict",
			Payload:    map[string]any{"courseId": request.CourseID, "status": string(result.Status)},
		}, nil
	case submit.Uncertain:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the aggregate save commit answer was lost; look the same operation up before deciding: %w", err)
	default:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the aggregate save failed: %w", err)
	}
}

// lookup asks the Runner for the receipt of the same OperationID. It performs no
// write.
func (a *aggregateAdapter) lookup(ctx context.Context, request saveEnrollmentsRequest) (submit.Outcome, error) {
	intent, err := aggregateIntent(request)
	if err != nil {
		return submit.Outcome{}, err
	}
	req, err := submit.RequestFromGrant(aggregateSpec, a.grant, intent)
	if err != nil {
		return submit.Outcome{}, err
	}
	return submit.ClassifyLookup(a.runner.Lookup(ctx, req, a.grant)), nil
}

// aggregateBindings resolves the aggregate binding to this adapter.
type aggregateBindings struct{ adapter *aggregateAdapter }

func (b aggregateBindings) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	if binding.Identity() != "roster/school.enrollment.save_all" {
		return nil, fmt.Errorf("aggregate adapter does not cover binding %s", binding.Identity())
	}
	return adapterFunc(func(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
		return b.adapter.Invoke(ctx, capability, input)
	}), nil
}

// newAggregateFixture installs the aggregate effect schema on the fixture
// database and returns a Runner plus a synthetic grant.
func newAggregateFixture(t *testing.T, dsn string) (*pgxpool.Pool, effectcommit.Runner, legacyauthorization.AuthorizationGrant) {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open aggregate pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, aggregateSchemaDDL()); err != nil {
		t.Fatalf("install aggregate effect schema: %v", err)
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, aggregateEffectSchema)
	if err != nil {
		t.Fatalf("build aggregate effect provider: %v", err)
	}
	epochs := legacyauthorization.AuthorityEpochs{Source: "mdp-authority", SubjectLink: 1, Membership: 1, Policy: 1}
	grant := legacyauthorization.AuthorizationGrant{
		SubjectID: "legacy-editor",
		Action:    "execute",
		Resource:  "school.enrollment.save_all",
		Epochs:    &epochs,
	}
	return pool, effectcommit.Runner{Provider: provider}, grant
}
