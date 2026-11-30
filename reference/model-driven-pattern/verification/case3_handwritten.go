package mdpverify

import (
	"context"
	"encoding/json"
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

// This file is case 3's composition: a handwritten capability whose effect is
// (a) a TEI row, (b) an external-effect stand-in, and (c) a receipt — all three
// in one PostgreSQL transaction, behind the existing effectcommit.Runner.
//
// Nothing here is a product runtime. It is the reference shape a deployment
// supplies for `realize school.student.notify with custom go`, and it deliberately
// keeps the unapproved provisional parts visible.

const (
	effectSchema          = "tei_mdp_effect"
	notifyApplication     = "roster"
	notifyCapability      = "school.student.notify"
	notifyExpectedVersion = 0
)

// effectSchemaDDL installs the reference effectcommit schema. It is test-only
// DDL: a deployment installs its own, with its own privileges. Everything the
// business effect needs is in the routine body below, so the Runner core still
// knows nothing about school.students.
func effectSchemaDDL() string {
	s := effectSchema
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
DROP TABLE IF EXISTS public.notify_outbox;
CREATE TABLE public.notify_outbox (
  operation_id text PRIMARY KEY,
  student_id bigint NOT NULL,
  channel text NOT NULL,
  sent_at timestamptz NOT NULL DEFAULT NOW());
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
  INSERT INTO public.notify_outbox (operation_id, student_id, channel)
    VALUES (p_operation, v_student, v_channel)
    ON CONFLICT (operation_id) DO NOTHING;
  IF NOT FOUND THEN RETURN -1; END IF;
  RETURN 1;
END $f$;`
}

// jsonPayload is the handwritten adapter's own serialisation of the typed
// request. The bytes are what the Runner's request hash covers, so the typed
// fields and the effect payload cannot drift apart.
func jsonPayload(request notifyRequest) ([]byte, error) {
	return json.Marshal(struct {
		StudentID    int64  `json:"studentId"`
		Notification string `json:"notification"`
		Channel      string `json:"channel"`
	}{request.StudentID, request.Notification, request.Channel})
}

// notifyIntent is the handwritten adapter's claim about one notification. The
// OperationID is deterministic, so an unknown commit can be recovered by Lookup
// with the same OperationID instead of a new one.
func notifyIntent(request notifyRequest) (submit.Intent, error) {
	payload, err := jsonPayload(request)
	if err != nil {
		return submit.Intent{}, err
	}
	return submit.Intent{
		OperationID:     fmt.Sprintf("notify/%d/%s", request.StudentID, request.Notification),
		ExpectedVersion: notifyExpectedVersion,
		Payload:         payload,
	}, nil
}

// handwrittenNotifyAdapter implements school.student.notify through the
// effectcommit.Runner. It is the handwritten-code connection: the business body
// is the Owner routine the deployment installs, while the authority check,
// receipt, CAS and commit order stay in the shared Runner.
type handwrittenNotifyAdapter struct {
	runner effectcommit.Runner
	grant  legacyauthorization.AuthorizationGrant
}

var notifySpec = submit.Spec{Application: notifyApplication, Capability: notifyCapability}

func (a *handwrittenNotifyAdapter) Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
	if capability != notifyCapability {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("handwritten adapter does not implement capability %s", capability)
	}
	request, ok := input.(notifyRequest)
	if !ok {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("school.student.notify needs the typed notifyRequest envelope")
	}
	intent, err := notifyIntent(request)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	req, err := submit.RequestFromGrant(notifySpec, a.grant, intent)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	result, err := a.runner.Execute(ctx, req, a.grant)
	switch submit.Classify(result, err).Disposition {
	case submit.Committed:
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "notified",
			Payload:    map[string]any{"notificationId": request.Notification, "operationId": intent.OperationID},
		}, nil
	case submit.Replayed:
		// This call performed no write. Keeping it apart from "notified" is this
		// harness's reading, not an approved disposition mapping.
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "not_sent",
			Payload:    map[string]any{"notificationId": request.Notification, "replayed": true},
		}, nil
	case submit.NotCommitted:
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutcome,
			Outcome:    "not_sent",
			Payload:    map[string]any{"notificationId": request.Notification, "status": string(result.Status)},
		}, nil
	case submit.Uncertain:
		// The commit answer was lost. The effect may or may not be stored, so
		// this must not become a business answer; the caller has to Lookup.
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the notification commit answer was lost; look the same operation up before deciding: %w", err)
	default:
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("the notification effect failed: %w", err)
	}
}

// lookupNotify asks the Runner for the receipt of the deterministic OperationID.
// It is the recovery path after an Uncertain result and performs no write.
func (a *handwrittenNotifyAdapter) lookupNotify(ctx context.Context, request notifyRequest) (submit.Outcome, error) {
	intent, err := notifyIntent(request)
	if err != nil {
		return submit.Outcome{}, err
	}
	req, err := submit.RequestFromGrant(notifySpec, a.grant, intent)
	if err != nil {
		return submit.Outcome{}, err
	}
	return submit.ClassifyLookup(a.runner.Lookup(ctx, req, a.grant)), nil
}

// handwrittenBindings resolves only the notify binding.
type handwrittenBindings struct{ adapter *handwrittenNotifyAdapter }

func (h handwrittenBindings) ResolveAdapter(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	if binding.Identity() != "roster/school.student.notify" {
		return nil, fmt.Errorf("handwritten adapter does not cover binding %s", binding.Identity())
	}
	return adapterFunc(func(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error) {
		return h.adapter.Invoke(ctx, capability, input)
	}), nil
}

// ackLossProvider delegates to the real Provider but loses the Commit answer
// after the commit itself succeeded, which is the response-loss case this
// objective asks about. It declares its own weaker guarantee level, so the run
// cannot be read as the declared provider's stronger claim.
type ackLossProvider struct{ inner effectcommit.Provider }

func (p ackLossProvider) Begin(ctx context.Context) (effectcommit.Transaction, error) {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return ackLossTx{Transaction: tx}, nil
}

func (ackLossProvider) Guarantee() effectcommit.Guarantee {
	return effectcommit.Guarantee{
		Level:  effectcommit.GuaranteeNotAtomic,
		Reason: "reference ack-loss wrapper loses the commit answer",
	}
}

type ackLossTx struct{ effectcommit.Transaction }

func (t ackLossTx) Commit(ctx context.Context) error {
	if err := t.Transaction.Commit(ctx); err != nil {
		return err
	}
	return fmt.Errorf("reference ack loss: the commit succeeded but its answer was lost")
}

// notifyFixture opens the effectcommit schema on the fixture database.
type notifyFixture struct {
	pool     *pgxpool.Pool
	provider effectpostgres.Provider
	runner   effectcommit.Runner
	grant    legacyauthorization.AuthorizationGrant
}

func newNotifyFixture(t *testing.T, dsn string) *notifyFixture {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open effect pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, effectSchemaDDL()); err != nil {
		t.Fatalf("install effect schema: %v", err)
	}
	provider, err := effectpostgres.NewWithTrustedOwnerRoutine(pool, effectSchema)
	if err != nil {
		t.Fatalf("build effect provider: %v", err)
	}
	epochs := legacyauthorization.AuthorityEpochs{Source: "mdp-authority", SubjectLink: 1, Membership: 1, Policy: 1}
	return &notifyFixture{
		pool:     pool,
		provider: provider,
		runner:   effectcommit.Runner{Provider: provider},
		grant: legacyauthorization.AuthorizationGrant{
			SubjectID: "legacy-editor",
			Action:    "execute",
			Resource:  notifyCapability,
			Epochs:    &epochs,
		},
	}
}

// adapter returns the handwritten adapter with the given runner.
func (f *notifyFixture) adapter(runner effectcommit.Runner) *handwrittenNotifyAdapter {
	return &handwrittenNotifyAdapter{runner: runner, grant: f.grant}
}
