package concern

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/failure"
)

// classifiedFailure is a failure with a chosen classification, so a test can
// check what the chain preserves and what it reports.
type classifiedFailure struct {
	code    string
	kind    failure.Kind
	retry   failure.RetryPolicy
	unknown bool
}

func (f classifiedFailure) Error() string          { return f.code + ": classified" }
func (f classifiedFailure) FailureCode() string    { return f.code }
func (f classifiedFailure) FailureMessage() string { return "classified" }
func (f classifiedFailure) FailureCause() error    { return nil }
func (f classifiedFailure) Kind() failure.Kind     { return f.kind }
func (f classifiedFailure) Retryable() failure.RetryPolicy {
	return f.retry
}
func (f classifiedFailure) HasEffectUnknown() bool { return f.unknown }

var _ failure.Failure = classifiedFailure{}

func TestARequiredNotificationRecordThatCannotBeStoredIsNotACleanSuccess(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{observation: Observation{Code: "sent", Delivery: DeliverySent}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, true, notification))
	engine := Engine{Plan: plan, Sink: SinkFunc(func(context.Context, []Record) error {
		return errors.New("notification ledger unavailable")
	})}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a record failure: a required notification record that was not stored is not a clean success")
	}
	if got := failureCode(t, err); got != "CONCERN_RECORD_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_FAILED", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
}

func TestACommitFailureWhoseRollbackAlsoFailsReportsBoth(t *testing.T) {
	unit := &fakeUnitOfWork{commitErr: errors.New("commit failed"), rollbackErr: errors.New("rollback failed")}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, &preconditionHandler{}))
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the commit failure")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_COMMIT_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_COMMIT_FAILED", got)
	}
	if result.Transaction != TransactionRollbackFailed {
		t.Fatalf("transaction state = %q, want %q: the rollback was attempted after the failed commit and also failed", result.Transaction, TransactionRollbackFailed)
	}
	if !strings.Contains(err.Error(), "rollback") {
		t.Fatalf("failure message %q does not state the failed rollback", err.Error())
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true after a failed commit and rollback")
	}
}

func TestARequiredObserverThatReportsABusinessRejectionIsStillReportedAsTechnical(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	observer := &testHandler{err: classifiedFailure{code: "NOTIFICATION_DENIED", kind: failure.BusinessRejection, retry: failure.NotRetryable}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, true, observer))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the required observer failure")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure: the effect already committed, so a reported business rejection is not a refusal of the work", got)
	}
	if got := failureCode(t, err); got != "CONCERN_OBSERVER_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_FAILED", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
}

func TestARequiredGuardKeepsTheClassifiedRetryPolicy(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{err: classifiedFailure{code: "POLICY_REFUSED", kind: failure.BusinessRejection, retry: failure.NotRetryable}}
	plan := mustResolve(t, contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 0, true, guard))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the guard refusal")
	}
	if got := mustKind(t, err); got != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want business rejection", got)
	}
	if retry := mustRetry(t, err); retry != failure.NotRetryable {
		t.Fatalf("retry policy = %q, want the contribution's own %q", retry, failure.NotRetryable)
	}
	if got := failureCode(t, err); got != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure code = %q, want CONCERN_GUARD_REFUSED", got)
	}
}

func TestAnInvalidDeliveryWordIsRecordedEvenWhenTheHandlerAlsoFails(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{err: errors.New("smtp unavailable"), observation: Observation{Delivery: "maybe"}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, true, notification))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the required observer failure")
	}
	record := recordByID(t, result, "notification")
	if record.Code != "CONCERN_DELIVERY_INVALID" {
		t.Fatalf("record code = %q, want CONCERN_DELIVERY_INVALID", record.Code)
	}
	if record.Delivery != "maybe" {
		t.Fatalf("record delivery = %q, want the contribution's own word recorded", record.Delivery)
	}
}

func TestARefusedGuardWhoseRecordsCannotBeStoredKeepsTheRefusalCause(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{err: classifiedFailure{code: "POLICY_REFUSED", kind: failure.BusinessRejection, retry: failure.NotRetryable}}
	plan := mustResolve(t, contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 0, true, guard))
	engine := Engine{Plan: plan, Sink: SinkFunc(func(context.Context, []Record) error {
		return errors.New("record store unavailable")
	})}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the record failure")
	}
	if got := failureCode(t, err); got != "CONCERN_RECORD_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_FAILED", got)
	}
	if got := mustKind(t, err); got != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want the refusal's own kind preserved", got)
	}
	if record := recordByID(t, result, "authorization"); record.Status != StatusRefused {
		t.Fatalf("guard record status = %q, want %q", record.Status, StatusRefused)
	}
}

func TestARecordFailureAfterACommittedTransactionDoesNotClaimUnknownEffect(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, &preconditionHandler{}),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, &testHandler{}),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit, Sink: SinkFunc(func(context.Context, []Record) error {
		return errors.New("audit store unavailable")
	})}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the record failure")
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = true, want false: the transaction committed, so the effect is known")
	}
	if result.Transaction != TransactionCommitted {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionCommitted)
	}
}
