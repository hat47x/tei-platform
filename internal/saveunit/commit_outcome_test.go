package saveunit

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/failure"
)

// commitAnswer writes when it is told to and answers COMMIT with err.
type commitAnswer struct {
	err    error
	stored *int
	writes bool
}

func (c commitAnswer) Commit(context.Context) error {
	if c.writes {
		*c.stored++
	}
	return c.err
}
func (commitAnswer) Rollback(context.Context) error { return nil }

// applyCounter counts the attempts. The transaction decides what is stored.
type applyCounter struct {
	*recordingStore
	applied int
}

func (s *applyCounter) ApplyChanges(context.Context, *SaveUnit, Transaction) (StoreSnapshot, []AppliedChange, error) {
	s.applied++
	return StoreSnapshot{}, []AppliedChange{{Data: "sales.order", Key: "order=ORD-1"}}, nil
}

// A save is tried again only when the first attempt is known to have stored
// nothing. MaxAttempts is 2 in every row, and no row may use the second.
func TestACommitWhoseOutcomeIsUnknownIsNotSavedAgain(t *testing.T) {
	refused := &pgconn.PgError{Code: "23514", Message: "check"}
	for _, c := range []struct {
		name        string
		answer      error
		writes      bool
		code        string
		retry       failure.RetryPolicy
		wantUnknown bool
	}{
		{"the reply is lost after the commit", errors.New("connection reset"), true, "SAVE_TRANSACTION_COMMIT_FAILED", failure.LookupFirst, true},
		{"completion unknown", &pgconn.PgError{Code: "40003"}, true, "SAVE_TRANSACTION_COMMIT_FAILED", failure.LookupFirst, true},
		{"a SaveError proves no rollback", &SaveError{Code: "SAVE_APPLY_FAILED", Message: "other"}, true, "SAVE_TRANSACTION_COMMIT_FAILED", failure.LookupFirst, true},
		{"a transaction that says unknown keeps it", &SaveError{Code: "OTHER", Cause: refused, EffectUnknown: true}, true, "SAVE_TRANSACTION_COMMIT_FAILED", failure.LookupFirst, true},
		{"the database refused", fmt.Errorf("commit: %w", refused), false, "SAVE_PG_WRITE_FAILED", failure.NotRetryable, false},
		{"the receipt is lost after the commit", nil, true, "SAVE_RECEIPT_FAILED", failure.LookupFirst, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			stored := 0
			store := &applyCounter{recordingStore: &recordingStore{MemoryStoreAdapter: &MemoryStoreAdapter{Store: newTestStore()}, failNext: true}}
			begin := UnitOfWorkTx{Start: func(context.Context) (Transaction, error) {
				return commitAnswer{err: c.answer, stored: &stored, writes: c.writes}, nil
			}}
			_, err := NewSaver(WithStore(store), WithUnitOfWork(begin), WithMaxAttempts(2)).Save(context.Background(), &SaveUnit{
				Application: "order_entry", Pattern: "order_entry.order_record", World: orderLineWorld(), OperationID: "op-1",
				Changes: []EntityChange{{Data: "sales.order", Kind: ChangeKindCreate, Key: "order=ORD-1", Fields: PatchSet{"sales.order.customer": {Value: strp("C1")}}}},
			})
			var got *SaveError
			if !errors.As(err, &got) || got.Code != c.code || got.Retryable() != c.retry || got.HasEffectUnknown() != c.wantUnknown {
				t.Errorf("err=%v, want %s %s unknown=%v", err, c.code, c.retry, c.wantUnknown)
			}
			if want := map[bool]int{true: 1}[c.writes]; store.applied != 1 || stored != want {
				t.Errorf("attempts=%d stored=%d, want 1 and %d", store.applied, stored, want)
			}
		})
	}
}
