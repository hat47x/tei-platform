package commandwrap

import (
	"context"
	"errors"
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
	"tei/internal/semantic"
)

// fakeExecutor is an existing command executor the adapter wraps without
// changing it. It counts the calls it received.
type fakeExecutor struct {
	calls  int
	result command.Result
	err    error
	onRun  func()
}

func (e *fakeExecutor) Execute(context.Context, command.Request) (command.Result, error) {
	e.calls++
	if e.onRun != nil {
		e.onRun()
	}
	return e.result, e.err
}

// fakeUnitOfWork mirrors the command transaction contract and counts calls.
type fakeUnitOfWork struct {
	begins    int
	commits   int
	rollbacks int
	beginErr  error
	onBegin   func()
}

func (u *fakeUnitOfWork) Begin(context.Context) (command.Transaction, error) {
	u.begins++
	if u.onBegin != nil {
		u.onBegin()
	}
	if u.beginErr != nil {
		return nil, u.beginErr
	}
	return &fakeTransaction{unit: u}, nil
}

type fakeTransaction struct{ unit *fakeUnitOfWork }

func (t *fakeTransaction) Commit(context.Context) error {
	t.unit.commits++
	return nil
}

func (t *fakeTransaction) Rollback(context.Context) error {
	t.unit.rollbacks++
	return nil
}

type testHandler struct {
	observation concern.Observation
	err         error
}

func (h testHandler) Handle(context.Context, concern.Operation) (concern.Observation, error) {
	return h.observation, h.err
}

func contribution(kind concern.Kind, join concern.JoinPoint, role concern.Role, order int, required bool, handler concern.Handler) concern.Contribution {
	return concern.Contribution{
		ID:       string(kind),
		Kind:     kind,
		Join:     join,
		Role:     role,
		Order:    order,
		Required: required,
		Contract: "tei.concern/v1",
		Handler:  handler,
	}
}

func request() command.Request {
	return command.Request{
		Application: "order_entry",
		Pattern:     "submit",
		Capability:  "sales.order.submit",
		Inputs:      map[string]string{"order_id": "1002"},
	}
}

func declaredEffect() command.Result {
	return command.Result{Effect: &semantic.DataEffect{Kind: semantic.DataEffectKind("update"), Data: "sales.order"}}
}

func TestTheAdapterRefusesBeforeTheWrappedExecutorWhenARequiredGuardRefuses(t *testing.T) {
	refusal := concern.Contribution{
		ID:       "authorization",
		Kind:     concern.KindAuthorization,
		Join:     concern.JoinBeforeEffect,
		Role:     concern.RoleGuard,
		Order:    0,
		Required: true,
		Contract: "tei.concern/v1",
		Handler:  testHandler{err: errors.New("not permitted")},
	}
	plan, err := concern.Resolve([]concern.Contribution{refusal})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	next := &fakeExecutor{result: declaredEffect()}
	adapter := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: &captureSink{}}}
	if _, runErr := adapter.Execute(context.Background(), request()); runErr == nil {
		t.Fatal("Execute() error = nil, want a guard refusal")
	}
	if next.calls != 0 {
		t.Fatalf("the wrapped executor ran %d times after a refused guard, want 0", next.calls)
	}
}

func TestTheAdapterLeavesTheExistingExecutorAndItsResultUnchanged(t *testing.T) {
	observer := concern.Contribution{
		ID:       "metrics",
		Kind:     concern.KindMetrics,
		Join:     concern.JoinAfterEffect,
		Role:     concern.RoleObserver,
		Order:    0,
		Required: false,
		Contract: "tei.concern/v1",
		Handler: testHandler{
			observation: concern.Observation{Code: "counted", Counts: map[string]int64{"commands": 1}},
		},
	}
	plan, err := concern.Resolve([]concern.Contribution{observer})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	next := &fakeExecutor{result: declaredEffect()}
	adapter := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: &captureSink{}}}
	result, runErr := adapter.Execute(context.Background(), request())
	if runErr != nil {
		t.Fatalf("Execute() error = %v, want nil", runErr)
	}
	if next.calls != 1 {
		t.Fatalf("the wrapped executor ran %d times, want exactly 1", next.calls)
	}
	if result.Effect == nil || result.Effect.Data != "sales.order" {
		t.Fatalf("the executor's own result was changed: %+v", result.Effect)
	}
	if result.Effect == nil {
		t.Fatal("the executor's reported effect was lost")
	}
}

func TestOnePlanWrapsTwoDifferentExistingExecutors(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		{
			ID:       "prepared-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  testHandler{observation: concern.Observation{Code: "prepared"}},
		},
		{
			ID:       "outcome-audit",
			Kind:     concern.KindAudit,
			Join:     concern.JoinAfterEffect,
			Role:     concern.RoleObserver,
			Order:    0,
			Required: true,
			Contract: "tei.concern/v1",
			Handler:  testHandler{observation: concern.Observation{Code: "audited"}},
		},
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	first := &fakeExecutor{result: command.Result{Outcome: &semantic.Outcome{Name: "submitted"}}}
	second := &fakeExecutor{result: declaredEffect()}
	for index, next := range []*fakeExecutor{first, second} {
		adapter := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: &captureSink{}}}
		if _, runErr := adapter.Execute(context.Background(), request()); runErr != nil {
			t.Fatalf("executor %d: Execute() error = %v", index, runErr)
		}
		if next.calls != 1 {
			t.Fatalf("executor %d ran %d times, want 1", index, next.calls)
		}
	}
}

func TestTheAdapterMapsANewRecordsSinkIntoACommandFailureWhenTheEffectMayExist(t *testing.T) {
	audit := concern.Contribution{
		ID:       "outcome-audit",
		Kind:     concern.KindAudit,
		Join:     concern.JoinAfterEffect,
		Role:     concern.RoleObserver,
		Order:    0,
		Required: true,
		Contract: "tei.concern/v1",
		Handler:  testHandler{observation: concern.Observation{Code: "audited"}},
	}
	plan, err := concern.Resolve([]concern.Contribution{audit})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	sinkErr := errors.New("audit sink unavailable")
	next := &fakeExecutor{result: declaredEffect()}
	adapter := Executor{
		Next:   next,
		Engine: concern.Engine{Plan: plan, Sink: concern.SinkFunc(func(context.Context, []concern.Record) error { return sinkErr })},
	}
	result, runErr := adapter.Execute(context.Background(), request())
	if runErr == nil {
		t.Fatal("Execute() error = nil, want the required record failure")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v does not implement failure.Failure", runErr)
	}
	if classified.FailureCode() != "CONCERN_RECORD_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_FAILED", classified.FailureCode())
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}
	if result.Effect == nil {
		t.Fatal("the committed executor result was hidden from the caller")
	}
	// Both ways the engine reports it keep the records: here, and when the run
	// already has a failure of its own.
	next.err = errors.New("write failed")
	_, bothErr := adapter.Execute(context.Background(), request())
	for _, err := range []error{runErr, bothErr} {
		var failed *concern.Error
		if !errors.As(err, &failed) || failed.Code != "CONCERN_RECORD_FAILED" || len(failed.Records) != 1 || failed.Records[0].Contribution != "outcome-audit" {
			t.Fatalf("the record that could not be stored is lost: %v", err)
		}
	}
}

func TestWrapInvokerRefusesATransactionPlanWhenTheBoundaryOwnsATransaction(t *testing.T) {
	unit := &fakeUnitOfWork{}
	next := &fakeExecutor{result: declaredEffect()}
	transaction := concern.Contribution{
		ID:       "transaction",
		Kind:     concern.KindTransaction,
		Join:     concern.JoinTransaction,
		Role:     concern.RoleBoundary,
		Order:    0,
		Required: true,
		Contract: "tei.concern/v1",
		Handler:  testHandler{},
	}
	plan, err := concern.Resolve([]concern.Contribution{transaction})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		Executor:   next,
		UnitOfWork: unit,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, wrapErr := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if wrapErr == nil {
		t.Fatal("WrapInvoker() error = nil, want a transaction conflict")
	}
	classified, ok := failure.AsFailure(wrapErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", wrapErr)
	}
	if classified.FailureCode() != "CONCERN_TRANSACTION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_CONFLICT", classified.FailureCode())
	}
	if classified.Kind() != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want business rejection", classified.Kind())
	}
	if classified.Retryable() != failure.NotRetryable {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.NotRetryable)
	}
	if invoke != nil {
		t.Fatal("WrapInvoker returned a callable boundary for a refused composition")
	}
	if inner.UnitOfWork == nil {
		t.Fatal("WrapInvoker changed the caller's invoker value")
	}
	if unit.begins != 0 {
		t.Fatalf("transaction began %d times before any invocation, want 0", unit.begins)
	}
}

func TestWrapInvokerKeepsTheBoundaryCompositionWhenNoTransactionIsDeclared(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, wrapErr := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if wrapErr != nil {
		t.Fatalf("WrapInvoker() error = %v, want nil", wrapErr)
	}
	if invoke == nil {
		t.Fatal("WrapInvoker returned no callable boundary")
	}
	if inner.Authorizer == nil {
		t.Fatal("WrapInvoker changed the caller's invoker value")
	}
}

func TestTheAdapterRefusesAMissingExecutorBeforeThePlanRuns(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter := Executor{Engine: concern.Engine{Plan: plan}}
	_, runErr := adapter.Execute(context.Background(), request())
	if runErr == nil {
		t.Fatal("Execute() error = nil, want a missing executor refusal")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "COMMAND_EXECUTOR_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want COMMAND_EXECUTOR_UNAVAILABLE", classified.FailureCode())
	}
}

func TestSnapshotInputsKeepsTheExecutorInputsOutOfContributionReach(t *testing.T) {
	inputs := map[string]string{"order_id": "1002"}
	snapshot := snapshotInputs(inputs)
	snapshot["order_id"] = "tampered"
	if inputs["order_id"] != "1002" {
		t.Fatal("snapshotInputs returned a shared map")
	}
	if snapshotInputs(nil) != nil {
		t.Fatal("snapshotInputs(nil) returned a non-nil map")
	}
}
