package hookwrap

import (
	"context"
	"testing"

	"tei/internal/concern"
	"tei/internal/failure"
	"tei/internal/hook"
)

// transactionMarkerKey marks the context value a ContextTransaction binds.
type transactionMarkerKey struct{}

// contextUnitOfWork is a transaction boundary that binds itself to a context, so
// the protected operation can observe the declared transaction.
type contextUnitOfWork struct {
	begins  int
	commits int
	bound   bool
}

func (u *contextUnitOfWork) Begin(context.Context) (concern.Transaction, error) {
	u.begins++
	return &contextTransaction{unit: u}, nil
}

type contextTransaction struct{ unit *contextUnitOfWork }

func (t *contextTransaction) Commit(context.Context) error   { t.unit.commits++; return nil }
func (t *contextTransaction) Rollback(context.Context) error { return nil }

func (t *contextTransaction) TransactionContext(ctx context.Context) context.Context {
	t.unit.bound = true
	return context.WithValue(ctx, transactionMarkerKey{}, true)
}

// R4: the engine binds the declared transaction to the context it gives the
// protected operation. A hook adapter that ignores that context silently loses
// the transaction for the hook body.
func TestR4TheHookBodyReceivesTheDeclaredTransactionContext(t *testing.T) {
	body := &fakeBody{onRun: func(ctx context.Context) {
		if marked, _ := ctx.Value(transactionMarkerKey{}).(bool); !marked {
			t.Error("the hook body did not receive the transaction-bound context")
		}
	}}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	unit := &contextUnitOfWork{}
	adapter, err := New(body, concern.Engine{Plan: plan, UnitOfWork: unit, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if runErr := adapter.Run(context.Background(), invocation()); runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if !unit.bound {
		t.Fatal("the engine did not bind the declared transaction to the context")
	}
	if body.runs != 1 {
		t.Fatalf("the hook body ran %d times, want 1", body.runs)
	}
}

func TestR4TheCallingHookBodyAlsoReceivesTheTransactionContext(t *testing.T) {
	calling := &fakeCallingBody{}
	calling.onRun = func(ctx context.Context) {
		if marked, _ := ctx.Value(transactionMarkerKey{}).(bool); !marked {
			t.Error("the calling hook body did not receive the transaction-bound context")
		}
	}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	unit := &contextUnitOfWork{}
	adapter, err := New(calling, concern.Engine{Plan: plan, UnitOfWork: unit, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if runErr := adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{}); runErr != nil {
		t.Fatalf("RunWithCaller() error = %v, want nil", runErr)
	}
	if calling.withCallerCalls != 1 {
		t.Fatalf("the calling body ran %d times, want 1", calling.withCallerCalls)
	}
}

func TestR4NewRefusesATypedNilHookBody(t *testing.T) {
	var body *fakeBody
	_, err := New(body, concern.Engine{})
	if err == nil {
		t.Fatal("New() accepted a typed nil hook body")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE", classified.FailureCode())
	}
}
