package commandwrap

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/concern/notifyoutbox"
	"tei/internal/concern/securityguard"
	"tei/internal/concern/sinkjsonl"
	"tei/internal/failure"
	"tei/internal/security/legacyauth"
	"tei/internal/semantic"
)

// The capstone runs one existing command boundary with all seven concern kinds
// attached at once: authentication and input inspection before the effect, a
// transaction around it, and audit, notification and metrics after it. The
// existing command.Invoker keeps its own authorization, period state, recorder
// and persistence observation.
//
// This synthetic run uses the existing legacy authentication adapter (reference
// fixtures) and the existing JSON Lines appender. It does not touch a database;
// the real-PostgreSQL variant lives beside this file and skips without a DSN.

const (
	capstoneUsersFixture = "../../../reference/legacy-auth/users.json"
)

type capstoneVerifier func(context.Context, string, string) (bool, error)

func (f capstoneVerifier) Verify(ctx context.Context, reference, presented string) (bool, error) {
	return f(ctx, reference, presented)
}

// capstoneCredentials maps the reference fixture's credential_ref to the
// synthetic reference credential. It is not a production credential check.
func capstoneCredentials() capstoneVerifier {
	expected := map[string]string{
		"credential-ref://legacy/order-editor": "editor-secret",
	}
	return func(_ context.Context, reference, presented string) (bool, error) {
		value, known := expected[reference]
		return known && value == presented, nil
	}
}

func capstoneFixedNow() time.Time { return time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC) }

// capstonePlan builds the seven-concern plan. auditPath and outboxPath are the
// real files the after-effect observers write; their content is read by the
// test after the run.
func capstonePlan(t *testing.T, auditPath, outboxPath string) concern.Plan {
	t.Helper()
	store, err := legacyauth.LoadFixtureStore(capstoneUsersFixture)
	if err != nil {
		t.Fatalf("LoadFixtureStore() error = %v", err)
	}
	authentication := securityguard.Authentication(
		legacyauth.Adapter{Store: store, Verifier: capstoneCredentials(), Now: capstoneFixedNow},
		legacyauth.AuthenticationCapability,
		"authenticated",
		func(operation concern.Operation) (any, error) {
			return legacyauth.Input{LoginID: operation.Reads["login"], Credential: operation.Reads["credential"]}, nil
		},
	)
	authentication.DenialReason = func(payload any) string {
		if denial, ok := payload.(legacyauth.AuthenticationDenial); ok {
			return denial.Reason
		}
		return ""
	}
	outbox := notifyoutbox.Queue{Path: outboxPath, Now: capstoneFixedNow}
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "authentication",
			Kind:     concern.KindAuthentication,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  authentication,
		},
		{
			ID:       "inspection",
			Kind:     concern.KindInspection,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    1,
			Required: true,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(_ context.Context, operation concern.Operation) (concern.Observation, error) {
				if operation.Reads["order"] == "" {
					return concern.Observation{Code: "order-required"}, failureAdvisory("the order input is empty")
				}
				return concern.Observation{Code: "inputs-ok"}, nil
			}),
		},
		{
			ID:       "transaction",
			Kind:     concern.KindTransaction,
			Join:     concern.JoinTransaction,
			Role:     concern.RoleBoundary,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "boundary-ok"}, nil
			}),
		},
		{
			ID:       "outcome-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "audited"}, nil
			}),
		},
		{
			ID:       "notification",
			Kind:     concern.KindNotification,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    1,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  outbox.Handler("notification"),
		},
		{
			ID:       "metrics",
			Kind:     concern.KindMetrics,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    2,
			Required: false,
			Contract: "tei.concern/v1",
			Handler: concern.HandlerFunc(func(context.Context, concern.Operation) (concern.Observation, error) {
				return concern.Observation{Code: "counted", Counts: map[string]int64{"commands": 1}}, nil
			}),
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	return plan
}

// failureAdvisory is a classified clean refusal a guard may report. It is a
// business rejection with no effect uncertainty, so an optional guard would be
// allowed to warn; this plan makes it required.
func failureAdvisory(message string) error { return advisoryRefusal{message: message} }

type advisoryRefusal struct{ message string }

func (r advisoryRefusal) Error() string                  { return "ADVISORY_REFUSAL: " + r.message }
func (r advisoryRefusal) FailureCode() string            { return "ADVISORY_REFUSAL" }
func (r advisoryRefusal) FailureMessage() string         { return r.message }
func (r advisoryRefusal) FailureCause() error            { return nil }
func (r advisoryRefusal) Kind() failure.Kind             { return failure.BusinessRejection }
func (r advisoryRefusal) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r advisoryRefusal) HasEffectUnknown() bool         { return false }

var _ failure.Failure = advisoryRefusal{}

func TestTheCapstoneAppliesAllConcernsToTheExistingCommandBoundary(t *testing.T) {
	directory := t.TempDir()
	auditPath := filepath.Join(directory, "audit.jsonl")
	outboxPath := filepath.Join(directory, "outbox.jsonl")
	plan := capstonePlan(t, auditPath, outboxPath)

	unit := &fakeUnitOfWork{}
	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: UnitOfWork{Next: unit},
		Sink:       sinkjsonl.Sink{Path: auditPath},
		Now:        func() time.Time { return capstoneFixedNow() },
	}
	next := &fakeExecutor{result: submittedResult()}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   next,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := Compose(inner, engine)
	if err != nil {
		t.Fatalf("Compose() error = %v", err)
	}
	request := commandRequest()
	request.Inputs["login"] = "legacy-order-editor"
	request.Inputs["credential"] = "editor-secret"
	result, runErr := invoke(context.Background(), request)
	if runErr != nil {
		t.Fatalf("Invoke() error = %v, want nil", runErr)
	}
	if next.calls != 1 {
		t.Fatalf("the existing executor ran %d times, want 1", next.calls)
	}
	if unit.begins != 1 || unit.commits != 1 || unit.rollbacks != 0 {
		t.Fatalf("transaction begins=%d commits=%d rollbacks=%d, want 1/1/0", unit.begins, unit.commits, unit.rollbacks)
	}
	if result.AuthorizationMode == "" {
		t.Fatal("the existing boundary's authorization mode was lost")
	}
	if result.Effect == nil || result.Effect.Data != "sales.order" {
		t.Fatalf("the executor's declared effect was changed: %+v", result.Effect)
	}

	// The audit sink holds one line per record, and every record says applied.
	records, err := sinkjsonl.Read(auditPath)
	if err != nil {
		t.Fatalf("read the audit sink: %v", err)
	}
	if len(records) != 6 {
		t.Fatalf("audit sink holds %d records, want 6 (one per declared contribution)", len(records))
	}
	for index, record := range records {
		if record.Status != concern.StatusApplied {
			t.Fatalf("record %d (%s) status = %q, want applied", index, record.Contribution, record.Status)
		}
	}
	// The audit record's delivery state and counts are visible, not inferred.
	var metricsRecord concern.Record
	for _, record := range records {
		if record.Contribution == "metrics" {
			metricsRecord = record
		}
	}
	if metricsRecord.Counts["commands"] != 1 {
		t.Fatalf("metrics counts = %v, want commands=1", metricsRecord.Counts)
	}
	if !metricsRecord.EffectApplied {
		t.Fatal("the observer record did not copy the committed effect report")
	}

	// The notification was queued, not sent.
	notifications, err := notifyoutbox.Read(outboxPath)
	if err != nil {
		t.Fatalf("read the notification outbox: %v", err)
	}
	if len(notifications) != 1 {
		t.Fatalf("outbox holds %d intents, want 1", len(notifications))
	}
	if notifications[0].Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("queued notification delivery = %q, want %q", notifications[0].Delivery, concern.DeliveryNotAttempted)
	}
}

func TestTheCapstoneStopsBeforeTheEffectWhenTheExistingAuthenticationAdapterRefuses(t *testing.T) {
	directory := t.TempDir()
	auditPath := filepath.Join(directory, "audit.jsonl")
	outboxPath := filepath.Join(directory, "outbox.jsonl")
	plan := capstonePlan(t, auditPath, outboxPath)

	unit := &fakeUnitOfWork{}
	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: UnitOfWork{Next: unit},
		Sink:       sinkjsonl.Sink{Path: auditPath},
		Now:        func() time.Time { return capstoneFixedNow() },
	}
	next := &fakeExecutor{result: submittedResult()}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   next,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := Compose(inner, engine)
	if err != nil {
		t.Fatalf("Compose() error = %v", err)
	}
	request := commandRequest()
	request.Inputs["login"] = "legacy-order-editor"
	request.Inputs["credential"] = "wrong"
	_, runErr := invoke(context.Background(), request)
	if runErr == nil {
		t.Fatal("Invoke() error = nil, want the authentication refusal")
	}
	if next.calls != 0 {
		t.Fatalf("the executor ran %d times after a refused guard, want 0", next.calls)
	}
	if unit.begins != 0 {
		t.Fatalf("the transaction began %d times after a refused guard, want 0", unit.begins)
	}
	// The existing command boundary wraps executor failures; the chain's own
	// refusal codes are kept in the cause chain.
	cause := errors.Unwrap(runErr)
	causeFailure, classified := failure.AsFailure(cause)
	if !classified {
		t.Fatalf("the chain failure is not in the cause chain: %v", runErr)
	}
	if causeFailure.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("cause code = %q, want CONCERN_GUARD_REFUSED", causeFailure.FailureCode())
	}
	if _, readErr := notifyoutbox.Read(outboxPath); readErr != nil {
		t.Fatalf("read the notification outbox: %v", readErr)
	}
	// The refused run writes one record per declaration: the refused guard and
	// the five not-reached contributions. Nothing was applied and nothing was
	// queued.
	records, readErr := sinkjsonl.Read(auditPath)
	if readErr != nil {
		t.Fatalf("read the audit sink: %v", readErr)
	}
	if len(records) != 6 {
		t.Fatalf("audit sink holds %d records after a refused run, want 6 (one per declaration)", len(records))
	}
	if records[0].Contribution != "authentication" || records[0].Status != concern.StatusRefused {
		t.Fatalf("first record = %+v, want authentication refused", records[0])
	}
	for _, record := range records[1:] {
		if record.Status != concern.StatusNotReached {
			t.Fatalf("record %s status = %q, want not-reached", record.Contribution, record.Status)
		}
	}
	notifications, readOutbox := notifyoutbox.Read(outboxPath)
	if readOutbox != nil {
		t.Fatalf("read the notification outbox: %v", readOutbox)
	}
	if len(notifications) != 0 {
		t.Fatalf("outbox holds %d intents after a refused run, want 0", len(notifications))
	}
}

// Ensure the capstone still compiles against the shared outcome type.
var _ = semantic.Outcome{Name: "submitted"}
