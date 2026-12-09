package concern

import (
	"context"
	"errors"
	"testing"

	"tei/internal/failure"
)

// R4: a typed nil handler is a non-nil interface value; Resolve must refuse it
// instead of admitting a declaration that panics when run.
type typedNilHandler struct{}

func (h *typedNilHandler) Handle(context.Context, Operation) (Observation, error) {
	return Observation{Code: "unreachable"}, nil
}

func TestR4ResolveRefusesATypedNilHandler(t *testing.T) {
	var handler *typedNilHandler
	entry := contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, handler)
	_, err := Resolve([]Contribution{entry})
	if err == nil {
		t.Fatal("Resolve() accepted a typed nil handler")
	}
	if got := failureCode(t, err); got != "CONCERN_HANDLER_REQUIRED" {
		t.Fatalf("Resolve() code = %q, want CONCERN_HANDLER_REQUIRED", got)
	}
}

// R5: a non-empty plan with no protected operation must still return one record
// per declaration, all not-reached, and must emit them through the sink.
func TestR5ANonEmptyPlanWithNoOperationReturnsEveryNotReachedRecord(t *testing.T) {
	var emitted []Record
	sink := SinkFunc(func(_ context.Context, records []Record) error {
		emitted = append(emitted, records...)
		return nil
	})
	plan := mustResolve(t,
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan, Sink: sink}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, nil)
	if err == nil {
		t.Fatal("Run() error = nil, want a missing-operation refusal")
	}
	if got := failureCode(t, err); got != "CONCERN_BASE_REQUIRED" {
		t.Fatalf("failure code = %q, want CONCERN_BASE_REQUIRED", got)
	}
	if len(result.Records) != 2 {
		t.Fatalf("records = %d, want one per declaration (2)", len(result.Records))
	}
	for index, record := range result.Records {
		if record.Status != StatusNotReached {
			t.Fatalf("record %d status = %q, want not-reached", index, record.Status)
		}
	}
	if len(emitted) != 2 {
		t.Fatalf("sink received %d records, want 2: the not-reached records must be emitted too", len(emitted))
	}
}

// R4: a unit of work that returns no transaction succeeds at the interface level
// but leaves the declared boundary unstarted. The engine must refuse it before
// the operation rather than report a committed run with no transaction.
type nilTransactionUnitOfWork struct{ begins int }

func (u *nilTransactionUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	return nil, nil
}

type typedNilTransactionUnitOfWork struct{ begins int }

func (u *typedNilTransactionUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	var transaction *fakeTransaction
	return transaction, nil
}

func TestR4BeginThatReturnsNoTransactionIsRefusedBeforeTheOperation(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	unit := &nilTransactionUnitOfWork{}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()))
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a refusal for a unit of work that returns no transaction")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_BEGIN_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_BEGIN_FAILED", got)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
	if result.Transaction != TransactionBeginFailed {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionBeginFailed)
	}
}

func TestR4BeginThatReturnsATypedNilTransactionIsRefused(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	unit := &typedNilTransactionUnitOfWork{}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()))
	engine := Engine{Plan: plan, UnitOfWork: unit}
	if _, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run); err == nil {
		t.Fatal("Run() error = nil, want a refusal for a typed nil transaction")
	} else if got := failureCode(t, err); got != "CONCERN_TRANSACTION_BEGIN_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_BEGIN_FAILED", got)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
}

// R3: an optional observer that returns an unclassified error together with an
// undeclared delivery word must stop. The delivery word is not an excuse to
// classify the unknown failure as clean and warn through it.
func TestR3AnOptionalObserverWithUnclassifiedFailureAndUnknownDeliveryStops(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	observer := &testHandler{
		observation: Observation{Delivery: "maybe"},
		err:         errors.New("probe"),
	}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, observer))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: an unclassified failure is not a warning")
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true for an unclassified failure")
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	record := recordByID(t, result, "notification")
	if record.Status != StatusFailed {
		t.Fatalf("record status = %q, want failed", record.Status)
	}
	if record.Code != "CONCERN_DELIVERY_INVALID" {
		t.Fatalf("record code = %q, want CONCERN_DELIVERY_INVALID", record.Code)
	}
}

// R6: an observer failure whose classified Kind is a business rejection but whose
// effect may be unknown must not be reported as a business rejection after the
// commit. The uncertainty is preserved; the Kind is technical.
func TestR6AnUncertainBusinessRejectionFromARequiredObserverIsStillTechnical(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	observer := &testHandler{err: classifiedFailure{
		code:    "OBSERVER_REFUSED",
		kind:    failure.BusinessRejection,
		retry:   failure.LookupFirst,
		unknown: true,
	}}
	plan := mustResolve(t, contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, observer))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the observer failure")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure: a committed effect must not be read as a business refusal", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true")
	}
}

func TestR6AnUncertainBusinessRejectionFromAnOptionalObserverIsStillTechnical(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	observer := &testHandler{err: classifiedFailure{
		code:    "OBSERVER_REFUSED",
		kind:    failure.BusinessRejection,
		retry:   failure.LookupFirst,
		unknown: true,
	}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, observer))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: the observation may already be applied")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure", got)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true")
	}
}

// R6 responsibility boundary: the chain records the handler's own words. It
// cannot know which of them are secrets, so the handler (the owner of that
// content) is responsible for what it puts in Message/Code/error text. Reads are
// not copied into Result/Record by the chain itself.
func TestR6TheEngineRecordsHandlerSuppliedMessagesWithoutRedaction(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	observer := &testHandler{observation: Observation{Code: "note", Message: "handler-supplied detail"}}
	plan := mustResolve(t, contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, observer))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	record := recordByID(t, result, "metrics")
	if record.Message != "handler-supplied detail" {
		t.Fatalf("record message = %q, want the handler-supplied text recorded", record.Message)
	}
}
