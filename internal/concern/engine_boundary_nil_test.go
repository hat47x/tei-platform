package concern

import (
	"context"
	"testing"
)

// B2/F6-A (#8328): a transaction that claims the ContextTransaction contract
// but returns no usable context must not be reported as bound. Two shapes are
// covered because Go's plain nil check only catches the first:
//   - a plain nil context;
//   - a typed nil context (a nil pointer value assigned to the interface), which
//     passes `bound != nil` and would otherwise be handed to the body as an
//     invalid context.
//
// In both cases the engine keeps the original context, marks
// OperationTransaction false, opens and commits exactly one transaction, never
// rolls back, and still records the boundary contribution. A valid bound
// context is the positive contrast: OperationTransaction is true and the body
// receives that context, not the original one.
type nilContextUnitOfWork struct {
	begins, commits, rollbacks int
	contextFor                 func(context.Context) context.Context
}

func (u *nilContextUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	return &nilContextTransaction{unit: u, contextFor: u.contextFor}, nil
}

type nilContextTransaction struct {
	unit *nilContextUnitOfWork
	// contextFor decides which context the transaction reports. Nil means a
	// plain nil context.
	contextFor func(context.Context) context.Context
}

func (t *nilContextTransaction) Commit(context.Context) error {
	t.unit.commits++
	return nil
}

func (t *nilContextTransaction) Rollback(context.Context) error {
	t.unit.rollbacks++
	return nil
}

func (t *nilContextTransaction) TransactionContext(ctx context.Context) context.Context {
	if t.contextFor == nil {
		return nil
	}
	return t.contextFor(ctx)
}

// contextMarkKey is a named local key for the context checks.
type contextMarkKey struct{}

// typedNilContext is a nil pointer value that still satisfies context.Context
// through its embedded interface. Assigning it to a context.Context produces a
// typed nil the engine must not treat as usable.
type typedNilContext struct{ context.Context }

func typedNilContextValue() context.Context {
	var value *typedNilContext
	return value
}

func TestB2ATransactionThatReturnsANilContextIsNotReportedAsBound(t *testing.T) {
	testCases := []struct {
		name         string
		contextFor   func(context.Context) context.Context
		wantBound    bool
		wantMarker   string
		wantRecords  int
		mustNeverNil bool
	}{
		{
			name:         "plain nil context",
			contextFor:   nil,
			wantBound:    false,
			wantMarker:   "original",
			wantRecords:  1,
			mustNeverNil: true,
		},
		{
			name:         "typed nil context",
			contextFor:   func(context.Context) context.Context { return typedNilContextValue() },
			wantBound:    false,
			wantMarker:   "original",
			wantRecords:  1,
			mustNeverNil: true,
		},
		{
			name: "valid bound context",
			contextFor: func(context.Context) context.Context {
				return context.WithValue(context.Background(), contextMarkKey{}, "bound")
			},
			wantBound:   true,
			wantMarker:  "bound",
			wantRecords: 1,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()))
			unit := &nilContextUnitOfWork{contextFor: testCase.contextFor}
			engine := Engine{
				Plan:       plan,
				UnitOfWork: unit,
				Sink:       SinkFunc(func(context.Context, []Record) error { return nil }),
			}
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
			if value, _ := baseCtx.Value(contextMarkKey{}).(string); value != testCase.wantMarker {
				t.Fatalf("the operation context marker = %q, want %q", value, testCase.wantMarker)
			}
			if result.OperationTransaction != testCase.wantBound {
				t.Fatalf("Result.OperationTransaction = %v, want %v", result.OperationTransaction, testCase.wantBound)
			}
			if result.Transaction != TransactionCommitted {
				t.Fatalf("transaction state = %q, want committed", result.Transaction)
			}
			if unit.begins != 1 || unit.commits != 1 || unit.rollbacks != 0 {
				t.Fatalf("transaction begins=%d commits=%d rollbacks=%d, want 1/1/0", unit.begins, unit.commits, unit.rollbacks)
			}
			if len(result.Records) != testCase.wantRecords {
				t.Fatalf("records = %d, want %d", len(result.Records), testCase.wantRecords)
			}
			if len(result.Records) > 0 && result.Records[0].Contribution != "transaction" {
				t.Fatalf("record contribution = %q, want transaction", result.Records[0].Contribution)
			}
		})
	}
}
