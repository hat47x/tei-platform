package mdpverify

import (
	"context"
	"database/sql"
	"fmt"

	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/core"
	"tei/internal/realization"
	"tei/internal/security/effectcommit"
	effectpostgres "tei/internal/security/effectcommit/postgres"
	"tei/internal/security/effectcommit/submit"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic/capabilityinvoke"
)

// This file is case 9: the external-effect acknowledgement. The effectcommit
// Runner proves that the local row, the receipt and the commit are one
// transaction. It does NOT prove that an external receiver observed anything —
// a notification that left the database has no receipt on the other side.
//
// The reference composition below keeps that distinction visible: the local
// effect commits through the Runner, and a separate acknowledgement row records
// what the receiver answered. When the acknowledgement is missing the operation
// must not report that the receiver observed the effect.

const externalEffectSchema = "tei_mdp_external"

// externalSchemaDDL installs the reference schema for the acknowledgement case.
func externalSchemaDDL() string {
	s := externalEffectSchema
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
  ('roster','school.student.notify','legacy-editor','execute','school.student.notify','mdp-authority',1,1,1,TRUE);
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
CREATE TABLE IF NOT EXISTS ` + s + `.acks (
  operation_id text PRIMARY KEY,
  receiver text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT NOW());
CREATE OR REPLACE FUNCTION ` + s + `.apply_owner_effect(
  p_application text, p_resource text, p_expected bigint, p_payload bytea, p_operation text)
RETURNS bigint LANGUAGE plpgsql SECURITY INVOKER SET search_path = pg_catalog, pg_temp AS $f$
DECLARE v_doc jsonb; v_student bigint; v_notification text; v_channel text;
BEGIN
  BEGIN
    v_doc := convert_from(p_payload,'UTF8')::jsonb;
    v_student := (v_doc->>'studentId')::bigint;
    v_notification := v_doc->>'notification';
    v_channel := v_doc->>'channel';
  EXCEPTION WHEN others THEN RETURN -2;
  END;
  IF v_student IS NULL OR v_notification IS NULL OR v_channel IS NULL THEN RETURN -2; END IF;
  IF p_expected <> 0 THEN RETURN 0; END IF;
  INSERT INTO public.school_notifications (notification_id, student_id, channel)
    VALUES (v_notification, v_student, v_channel)
    ON CONFLICT (notification_id) DO NOTHING;
  IF NOT FOUND THEN RETURN -1; END IF;
  RETURN 1;
END $f$;`
}

// externalNotifyAdapter commits the local effect through the Runner and then
// records the receiver's acknowledgement separately. The acknowledgement is
// deliberately NOT part of the Runner transaction: it belongs to the receiver, it
// can arrive after the commit, and it can be lost.
type externalNotifyAdapter struct {
	runner   effectcommit.Runner
	grant    legacyauthorization.AuthorizationGrant
	receiver *sql.DB
	// ackFails makes the acknowledgement write fail, which is how a receiver
	// that did not accept the message looks from this side.
	ackFails bool
}

var externalSpec = submit.Spec{Application: "roster", Capability: "school.student.notify"}

func (a *externalNotifyAdapter) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	request, ok := input.(notifyRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.student.notify needs the typed notifyRequest envelope")
	}
	intent, err := notifyIntent(request)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	req, err := submit.RequestFromGrant(externalSpec, a.grant, intent)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	result, err := a.runner.Execute(ctx, req, a.grant)
	classified := submit.Classify(result, err)
	switch classified.Disposition {
	case submit.Committed, submit.Replayed:
		// The local effect is committed (or was already committed). Neither
		// disposition says anything about the receiver.
		acknowledged, ackErr := a.recordAcknowledgement(ctx, intent.OperationID)
		if ackErr != nil || !acknowledged {
			// The local effect stands, but the receiver's acknowledgement is
			// missing. Report that as its own outcome instead of "notified".
			return capabilityinvoke.BusinessResult{
				Capability: capability,
				Mode:       capabilityinvoke.ResultOutcome,
				Outcome:    "not_sent",
				Payload: map[string]any{
					"notificationId": request.Notification,
					"operationId":    intent.OperationID,
					"localEffect":    "committed",
					"receiverAck":    "missing",
				},
			}, nil
		}
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "notified",
			Payload: map[string]any{
				"notificationId": request.Notification,
				"operationId":    intent.OperationID,
				"localEffect":    "committed",
				"receiverAck":    "observed",
			},
		}, nil
	case submit.NotCommitted:
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "not_sent",
			Payload:    map[string]any{"notificationId": request.Notification, "localEffect": "not-committed"},
		}, nil
	case submit.Uncertain:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the notification commit answer was lost; look the same operation up before deciding: %w", err)
	default:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the notification effect failed: %w", err)
	}
}

// recordAcknowledgement writes the receiver's answer on its own connection. It
// returns false when the receiver did not accept the message.
func (a *externalNotifyAdapter) recordAcknowledgement(ctx context.Context, operationID string) (bool, error) {
	if a.ackFails {
		return false, nil
	}
	if a.receiver == nil {
		return false, fmt.Errorf("no receiver connection is wired")
	}
	tx, err := a.receiver.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO "`+externalEffectSchema+`"."acks" (operation_id, receiver) VALUES ($1, $2)
		 ON CONFLICT (operation_id) DO NOTHING`, operationID, "reference-receiver"); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// acknowledgementOf reads the recorded acknowledgement, if any.
func (a *externalNotifyAdapter) acknowledgementOf(ctx context.Context, operationID string) (string, bool, error) {
	var receiver string
	err := a.receiver.QueryRowContext(ctx,
		`SELECT receiver FROM "`+externalEffectSchema+`"."acks" WHERE operation_id = $1`, operationID).Scan(&receiver)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return receiver, true, nil
}

// lookupLocal asks the Runner for the receipt of the same OperationID. It says
// nothing about the receiver's acknowledgement.
func (a *externalNotifyAdapter) lookupLocal(ctx context.Context, request notifyRequest) (submit.Outcome, error) {
	intent, err := notifyIntent(request)
	if err != nil {
		return submit.Outcome{}, err
	}
	req, err := submit.RequestFromGrant(externalSpec, a.grant, intent)
	if err != nil {
		return submit.Outcome{}, err
	}
	return submit.ClassifyLookup(a.runner.Lookup(ctx, req, a.grant)), nil
}

// externalBindings resolves the notify binding to this adapter.
type externalBindings struct{ adapter *externalNotifyAdapter }

func (b externalBindings) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	if binding.Identity() != "roster/school.student.notify" {
		return nil, fmt.Errorf("external adapter does not cover binding %s", binding.Identity())
	}
	return adapterFunc(func(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
		return b.adapter.Invoke(ctx, capability, input)
	}), nil
}

// newExternalFixture installs the acknowledgement schema and returns a Runner,
// grant and a receiver pool.
func newExternalFixture(t *testing.T, dsn string) (*sql.DB, effectcommit.Runner, legacyauthorization.AuthorizationGrant) {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open external effect pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, externalSchemaDDL()); err != nil {
		t.Fatalf("install external effect schema: %v", err)
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, externalEffectSchema)
	if err != nil {
		t.Fatalf("build external effect provider: %v", err)
	}
	receiver, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open receiver connection: %v", err)
	}
	t.Cleanup(func() { receiver.Close() })
	epochs := legacyauthorization.AuthorityEpochs{Source: "mdp-authority", SubjectLink: 1, Membership: 1, Policy: 1}
	grant := legacyauthorization.AuthorizationGrant{
		SubjectID: "legacy-editor",
		Action:    "execute",
		Resource:  "school.student.notify",
		Epochs:    &epochs,
	}
	return receiver, effectcommit.Runner{Provider: provider}, grant
}
