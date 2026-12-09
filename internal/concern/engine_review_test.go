package concern

import (
	"context"
	"encoding/json"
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

func TestARecordFailureAfterARefusalIsReportedAsItsOwnTechnicalFailure(t *testing.T) {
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
	// The record failure is its own fact: reporting the guard's BusinessRejection
	// kind here would tell a Kind-only caller that the request was refused when
	// the evidence for that refusal was not stored.
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure for the record failure", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q: a blind resend is not safe after the run", retry, failure.LookupFirst)
	}
	if failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = true, want false: a refused guard never reached the operation")
	}
	// The outer failure is the record failure; the guard refusal is its cause.
	cause := errors.Unwrap(err)
	causeFailure, isClassified := failure.AsFailure(cause)
	if !isClassified {
		t.Fatalf("the guard refusal is not in the cause chain: %v", err)
	}
	if causeFailure.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("cause code = %q, want CONCERN_GUARD_REFUSED", causeFailure.FailureCode())
	}
	if record := recordByID(t, result, "authorization"); record.Status != StatusRefused {
		t.Fatalf("guard record status = %q, want %q", record.Status, StatusRefused)
	}
}

func TestTheRunResultNeverCarriesTheDeclaredInputs(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: false}}
	seen := map[string]string{}
	plan := mustResolve(t, contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, concernReader{record: seen, inner: &testHandler{}}))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{
		Name:      "read/order_entry.recent_orders",
		RequestID: "req-1",
		Reads:     map[string]string{"login": "legacy-order-editor", "credential": "secret-value"},
	}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Operation.Reads != nil {
		t.Fatalf("Result carries declared inputs: %v", result.Operation.Reads)
	}
	encoded, marshalErr := json.Marshal(result)
	if marshalErr != nil {
		t.Fatalf("json.Marshal(result) error = %v", marshalErr)
	}
	if strings.Contains(string(encoded), "secret-value") {
		t.Fatalf("the serialized result contains an input value: %s", encoded)
	}
	if result.Operation.Name != "read/order_entry.recent_orders" || result.Operation.RequestID != "req-1" {
		t.Fatalf("Result lost the operation identity: %+v", result.Operation)
	}
	if seen["credential"] != "secret-value" {
		t.Fatal("the contribution did not see the declared read")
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
