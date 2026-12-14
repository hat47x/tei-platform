package commandwrap

import (
	"context"
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

// requiredRecordPlan declares one required audit record, so a composition that
// has no channel for records would drop it.
func requiredRecordPlan(t *testing.T) concern.Plan {
	t.Helper()
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{
			observation: concern.Observation{Code: "audited"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	return plan
}

func expectRecordChannelRefusal(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("error = nil, want CONCERN_RECORD_SINK_UNAVAILABLE")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_RECORD_SINK_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_SINK_UNAVAILABLE", classified.FailureCode())
	}
}

// B1: a typed nil Sink passes a plain `== nil` check while the engine treats it
// as no sink. The command compositions do not return concern records, so the
// required record is silently dropped. Every composition must refuse it before
// running.
func TestB1ComposeRefusesATypedNilSink(t *testing.T) {
	plan := requiredRecordPlan(t)
	var typedNil *captureSink
	var sink concern.Sink = typedNil
	if sink == nil {
		t.Fatal("the test fixture did not produce a typed nil interface")
	}
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, err := Compose(inner, concern.Engine{Plan: plan, Sink: sink})
	if err == nil {
		t.Fatal("Compose() accepted a typed nil sink with a required record")
	}
	expectRecordChannelRefusal(t, err)
	if invoke != nil {
		t.Fatal("Compose returned a callable boundary for a refused composition")
	}
}

func TestB1WrapInvokerRefusesATypedNilSink(t *testing.T) {
	plan := requiredRecordPlan(t)
	var typedNil *captureSink
	var sink concern.Sink = typedNil
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: sink})
	if err == nil {
		t.Fatal("WrapInvoker() accepted a typed nil sink with a required record")
	}
	expectRecordChannelRefusal(t, err)
	if invoke != nil {
		t.Fatal("WrapInvoker returned a callable boundary for a refused composition")
	}
}

func TestB1ExecutorRefusesATypedNilSink(t *testing.T) {
	plan := requiredRecordPlan(t)
	var typedNil *captureSink
	var sink concern.Sink = typedNil
	next := &fakeExecutor{result: declaredEffect()}
	executor := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: sink}}
	if _, err := executor.Execute(context.Background(), request()); err == nil {
		t.Fatal("Executor.Execute() accepted a typed nil sink with a required record")
	} else {
		expectRecordChannelRefusal(t, err)
	}
	if next.calls != 0 {
		t.Fatalf("the wrapped executor ran %d times, want 0", next.calls)
	}
}

// B1 control: an ordinary nil sink and a valid sink behave as before. The valid
// sink path must still store the required record.
func TestB1AnOrdinaryNilSinkIsStillRefusedAndAValidSinkStillStores(t *testing.T) {
	plan := requiredRecordPlan(t)
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	if _, err := Compose(inner, concern.Engine{Plan: plan}); err == nil {
		t.Fatal("Compose() accepted an ordinary nil sink with a required record")
	} else {
		expectRecordChannelRefusal(t, err)
	}

	sink := &captureSink{}
	next := &fakeExecutor{result: declaredEffect()}
	executor := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: sink}}
	if _, err := executor.Execute(context.Background(), request()); err != nil {
		t.Fatalf("Executor.Execute() error = %v, want nil with a valid sink", err)
	}
	if next.calls != 1 {
		t.Fatalf("the wrapped executor ran %d times, want 1", next.calls)
	}
	if len(sink.records) != 1 || sink.records[0].Status != concern.StatusApplied {
		t.Fatalf("sink records = %+v, want one applied record", sink.records)
	}
}

// B1 boundary distinction: a direct Engine call returns the records in Result
// even when the sink cannot store them. That contract is the engine's own; the
// command compositions are the ones that drop them.
func TestB1ADirectEngineCallReturnsTheRecordsWithATypedNilSink(t *testing.T) {
	var typedNil *captureSink
	var sink concern.Sink = typedNil
	plan := requiredRecordPlan(t)
	base := &fakeBase{}
	engine := concern.Engine{Plan: plan, Sink: sink}
	result, err := engine.Run(context.Background(), concern.Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil: the engine returns records in Result", err)
	}
	if len(result.Records) != 1 {
		t.Fatalf("Result.Records = %d, want 1", len(result.Records))
	}
	if base.calls != 1 {
		t.Fatalf("the protected operation ran %d times, want 1", base.calls)
	}
}

// B2: the concern UnitOfWork wraps a command transaction in a value type. A nil
// or typed nil transaction from Next becomes a non-nil wrapper, so the engine's
// "Begin returned no transaction" check cannot see it. Commit then panics.
type nilReturningUnitOfWork struct{}

func (nilReturningUnitOfWork) Begin(context.Context) (command.Transaction, error) { return nil, nil }

type typedNilReturningUnitOfWork struct{}

func (typedNilReturningUnitOfWork) Begin(context.Context) (command.Transaction, error) {
	var transaction *fakeTransaction
	return transaction, nil
}

func TestB2UnitOfWorkBeginRefusesMissingAndNilTransactions(t *testing.T) {
	cases := []struct {
		name string
		next command.UnitOfWork
	}{
		{name: "ordinary nil Next", next: nil},
		{name: "typed nil Next", next: func() command.UnitOfWork { var unit *fakeUnitOfWork; return unit }()},
		{name: "Next returns ordinary nil", next: nilReturningUnitOfWork{}},
		{name: "Next returns typed nil", next: typedNilReturningUnitOfWork{}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			unit := UnitOfWork{Next: testCase.next}
			transaction, err := unit.Begin(context.Background())
			if err == nil {
				t.Fatalf("Begin() = %T, nil; want a refusal for %s", transaction, testCase.name)
			}
			if transaction != nil {
				t.Fatalf("Begin() returned a transaction for %s", testCase.name)
			}
		})
	}
}

// B2 engine path: a wrapped-nil transaction must be refused before the operation,
// with no Commit/Rollback call and no panic.
func TestB2TheEngineRefusesATransactionHidByTheWrapper(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	base := &fakeBase{}
	engine := concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{Next: nilReturningUnitOfWork{}}}
	_, runErr := engine.Run(context.Background(), concern.Operation{Name: "op"}, base.run)
	if runErr == nil {
		t.Fatal("Run() error = nil, want CONCERN_TRANSACTION_BEGIN_FAILED")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "CONCERN_TRANSACTION_BEGIN_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_BEGIN_FAILED", classified.FailureCode())
	}
	if base.calls != 0 {
		t.Fatalf("the protected operation ran %d times, want 0", base.calls)
	}
}

// B2 control: a valid command transaction still runs through the wrapper.
func TestB2AValidWrappedTransactionStillRuns(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	unit := &fakeUnitOfWork{}
	base := &fakeBase{}
	engine := concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{Next: unit}, Sink: &captureSink{}}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "op"}, base.run)
	if runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if base.calls != 1 {
		t.Fatalf("the protected operation ran %d times, want 1", base.calls)
	}
	if result.Transaction != concern.TransactionCommitted {
		t.Fatalf("transaction state = %q, want committed", result.Transaction)
	}
	if unit.begins != 1 || unit.commits != 1 || unit.rollbacks != 0 {
		t.Fatalf("transaction begins=%d commits=%d rollbacks=%d, want 1/1/0", unit.begins, unit.commits, unit.rollbacks)
	}
}

// fakeBase counts the protected operation calls.
type fakeBase struct {
	calls int
}

func (b *fakeBase) run(context.Context) (concern.Outcome, error) {
	b.calls++
	return concern.Outcome{EffectApplied: true}, nil
}

// F3 (#8328): the abnormal paths must observe Commit/Rollback = 0, not only
// Base = 0. Two angles: a guard refusal stops before Begin (the wrapped unit of
// work is never opened), and the wrapper's own defense never reaches a nil
// transaction.
func TestF3AGuardRefusalBeforeBeginObservesZeroBeginCommitAndRollback(t *testing.T) {
	guardPlan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 10, true, testHandler{
			err: businessRefusal{code: "F3_GUARD_REFUSAL"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	unit := &fakeUnitOfWork{}
	base := &fakeBase{}
	engine := concern.Engine{Plan: guardPlan, UnitOfWork: UnitOfWork{Next: unit}, Sink: &captureSink{}}
	_, runErr := engine.Run(context.Background(), concern.Operation{Name: "op"}, base.run)
	if runErr == nil {
		t.Fatal("Run() error = nil, want the guard refusal")
	}
	if base.calls != 0 {
		t.Fatalf("the protected operation ran %d times, want 0", base.calls)
	}
	if unit.begins != 0 || unit.commits != 0 || unit.rollbacks != 0 {
		t.Fatalf("begins=%d commits=%d rollbacks=%d, want 0/0/0: the refusal must stop before Begin", unit.begins, unit.commits, unit.rollbacks)
	}
}

// F3: the wrapper defense keeps a nil (or typed nil) inner transaction from
// panicking: Commit and Rollback return the refusal instead.
func TestF3TheWrapperDefenseReturnsAnErrorInsteadOfPanickingOnANilTransaction(t *testing.T) {
	var typedNil *fakeTransaction
	cases := []wrappedTransaction{
		{next: nil},
		{next: typedNil},
	}
	for index, wrapper := range cases {
		if commitErr := wrapper.Commit(context.Background()); commitErr == nil {
			t.Fatalf("case %d: Commit() error = nil, want the defense refusal", index)
		}
		if rollbackErr := wrapper.Rollback(context.Background()); rollbackErr == nil {
			t.Fatalf("case %d: Rollback() error = nil, want the defense refusal", index)
		}
	}
}
