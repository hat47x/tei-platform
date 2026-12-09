package concern

import (
	"context"
	"testing"

	"tei/internal/failure"
)

// contextUnitOfWork is a transaction boundary that binds itself to a context.
type contextUnitOfWork struct {
	begins  int
	commits int
	bound   bool
}

func (u *contextUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	return &contextTransaction{unit: u}, nil
}

type contextTransaction struct{ unit *contextUnitOfWork }

func (t *contextTransaction) Commit(context.Context) error {
	t.unit.commits++
	return nil
}

func (t *contextTransaction) Rollback(context.Context) error { return nil }

func (t *contextTransaction) TransactionContext(ctx context.Context) context.Context {
	t.unit.bound = true
	type key struct{}
	return context.WithValue(ctx, key{}, true)
}

func TestAResultSaysWhetherTheOperationWasGivenTheDeclaredTransaction(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, &preconditionHandler{}))
	unit := &contextUnitOfWork{}
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !unit.bound {
		t.Fatal("the engine did not bind the transaction to the operation context")
	}
	if !result.OperationTransaction {
		t.Fatal("Result.OperationTransaction = false, want true when the transaction was bound")
	}
	if result.Transaction != TransactionCommitted || unit.commits != 1 {
		t.Fatalf("transaction state = %q commits = %d, want committed/1", result.Transaction, unit.commits)
	}
}

func TestAResultDoesNotClaimATransactionThatWasNotBound(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t, contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, &testHandler{}))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.OperationTransaction {
		t.Fatal("Result.OperationTransaction = true for a plan that declared no transaction")
	}
}

func TestAGuardRefusalSaysNoTransactionWasBound(t *testing.T) {
	guard := &testHandler{err: classifiedRefusalForTest()}
	plan := mustResolve(t,
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, guard),
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, &preconditionHandler{}),
	)
	unit := &contextUnitOfWork{}
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, (&baseCounter{}).run)
	if err == nil {
		t.Fatal("Run() error = nil, want the guard refusal")
	}
	if result.OperationTransaction {
		t.Fatal("Result.OperationTransaction = true although the operation never received a transaction")
	}
	if result.Transaction != TransactionNone {
		t.Fatalf("transaction state = %q, want none", result.Transaction)
	}
}

// classifiedRefusalForTest is a classified clean refusal for engine tests.
func classifiedRefusalForTest() error {
	return classifiedFailure{code: "TEST_REFUSAL", kind: failure.BusinessRejection, retry: failure.NotRetryable}
}
