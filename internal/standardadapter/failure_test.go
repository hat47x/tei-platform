package standardadapter

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/failure"
)

func TestFailureAtStatementClassifiesADatabaseRefusal(t *testing.T) {
	got := failureAtStatement(&pgconn.PgError{Code: "23514", Message: "check"})
	unified, ok := failure.AsFailure(got)
	if !ok || unified.Kind() != failure.BusinessRejection || unified.HasEffectUnknown() {
		t.Fatalf("statement 23514 failure = %#v (ok=%v), want business_rejection without unknown effect", got, ok)
	}
}

func TestFailureAtCommitClassifiesOnlyARollbackProof(t *testing.T) {
	refused := failureAtCommit(&pgconn.PgError{Code: "23514", Message: "check"})
	if unified, ok := failure.AsFailure(refused); !ok || unified.Kind() != failure.BusinessRejection || unified.HasEffectUnknown() {
		t.Fatalf("commit 23514 failure = %#v (ok=%v), want business_rejection without unknown effect", refused, ok)
	}

	for _, lost := range []error{
		errors.New("connection reset"),
		&pgconn.PgError{Code: "40003", Message: "completion unknown"},
	} {
		got := failureAtCommit(lost)
		if got != lost {
			t.Fatalf("a non-refusal commit error was converted: got %#v, want the original error", got)
		}
		if unified, ok := failure.AsFailure(got); ok {
			t.Fatalf("a non-refusal commit error became a known failure: %#v", unified)
		}
	}
}

func TestCommitFailureKeepsTheLostReplyUnclassified(t *testing.T) {
	got := &commitFailure{err: failureAtCommit(&pgconn.PgError{Code: "40003", Message: "completion unknown"})}
	if unified, ok := failure.AsFailure(got); ok {
		t.Fatalf("the commit marker exposed a classifiable failure for a lost reply: %#v", unified)
	}
}
