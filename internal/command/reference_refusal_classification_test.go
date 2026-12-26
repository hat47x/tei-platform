package command

import (
	"context"
	"errors"
	"testing"

	"tei/internal/failure"
	"tei/internal/semantic"
)

// The reference store checks before it writes and restores a refused delete, so
// its refusal is as final as the one PostgreSQL gives for the same request.
func TestReferenceRefusalsAreBusinessRejections(t *testing.T) {
	for _, c := range []struct {
		name, policy, outcome string
		kind                  semantic.DataEffectKind
		seeded                bool
	}{
		{"create of an existing record", "cascade", "already-exists", semantic.DataEffectCreate, true},
		{"update of a missing record", "cascade", "not-found", semantic.DataEffectUpdate, false},
		{"delete of a missing record", "cascade", "not-found", semantic.DataEffectDelete, false},
		{"restricted delete", "restrict", "rule-rejected", semantic.DataEffectDelete, true},
	} {
		store := NewMemoryStore()
		if c.seeded {
			seedDeleteStore(t, store)
		}
		world := deletePolicyWorld(c.policy)
		world.Semantics[0].Capabilities[0].Effect = &semantic.DataEffect{Kind: c.kind, Data: "sales.order"}
		direct := ReferenceDataExecutor{World: world, Store: store}
		for _, run := range []struct {
			executor Executor
			code     string
			retry    failure.RetryPolicy
		}{
			{direct, "COMMAND_BUSINESS_DENIED", failure.NotRetryable},
			// A wrapper may have written before it returned the same refusal.
			{wrappedReference{direct}, "COMMAND_EXECUTION_FAILED", failure.LookupFirst},
		} {
			_, err := Invoker{World: world, Executor: run.executor, Authorizer: ReferenceAuthorizer{}}.Invoke(context.Background(), request())
			var got *ExecutionError
			if !errors.As(err, &got) || got.Code != run.code || got.Retryable() != run.retry {
				t.Errorf("%s through %T: %v, want %s %s", c.name, run.executor, err, run.code, run.retry)
			}
			if outcome, _ := FailureOutcome(err); outcome != c.outcome {
				t.Errorf("%s: outcome=%q, want %q", c.name, outcome, c.outcome)
			}
		}
	}
}

type wrappedReference struct{ inner Executor }

func (w wrappedReference) Execute(ctx context.Context, request Request) (Result, error) {
	return w.inner.Execute(ctx, request)
}
