package concern

import (
	"context"
	"testing"
)

// B2: a transaction that claims the ContextTransaction contract but returns a
// nil context must not be reported as bound. The engine keeps the original
// context, marks OperationTransaction false, and the operation participates in
// no transaction rather than silently appearing to.
type nilContextUnitOfWork struct{ begins, commits int }

func (u *nilContextUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	return &nilContextTransaction{unit: u}, nil
}

type nilContextTransaction struct{ unit *nilContextUnitOfWork }

func (t *nilContextTransaction) Commit(context.Context) error   { t.unit.commits++; return nil }
func (t *nilContextTransaction) Rollback(context.Context) error { return nil }

func (t *nilContextTransaction) TransactionContext(context.Context) context.Context { return nil }

// contextMarkKey is a named local key for the original-context check.
type contextMarkKey struct{}

func TestB2ATransactionThatReturnsANilContextIsNotReportedAsBound(t *testing.T) {
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()))
	unit := &nilContextUnitOfWork{}
	engine := Engine{Plan: plan, UnitOfWork: unit, Sink: SinkFunc(func(context.Context, []Record) error { return nil })}
	original := context.WithValue(context.Background(), contextMarkKey{}, "original")
	var baseCtx context.Context
	baseCalls := 0
	result, err := engine.Run(original, Operation{Name: "op"}, func(ctx context.Context) (Outcome, error) {
		baseCtx = ctx
		baseCalls++
		return Outcome{EffectApplied: true}, nil
	})
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if baseCalls != 1 {
		t.Fatalf("the operation ran %d times, want 1", baseCalls)
	}
	if baseCtx == nil {
		t.Fatal("the operation received a nil context")
	}
	if value, _ := baseCtx.Value(contextMarkKey{}).(string); value != "original" {
		t.Fatalf("the operation did not receive the original context; marker = %q", value)
	}
	if result.OperationTransaction {
		t.Fatal("Result.OperationTransaction = true, want false for a nil-context transaction")
	}
	if result.Transaction != TransactionCommitted {
		t.Fatalf("transaction state = %q, want committed", result.Transaction)
	}
	if unit.begins != 1 || unit.commits != 1 {
		t.Fatalf("transaction begins=%d commits=%d, want 1/1", unit.begins, unit.commits)
	}
}
