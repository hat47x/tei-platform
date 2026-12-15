package command

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"tei/internal/failure"
)

type statedFailure struct {
	error
	retry   failure.RetryPolicy
	unknown bool
	cause   error
}

func (f statedFailure) Unwrap() error                  { return f.cause }
func (f statedFailure) FailureCode() string            { return "STATED" }
func (f statedFailure) FailureMessage() string         { return f.Error() }
func (f statedFailure) FailureCause() error            { return f.cause }
func (f statedFailure) Kind() failure.Kind             { return failure.TechnicalFailure }
func (f statedFailure) Retryable() failure.RetryPolicy { return f.retry }
func (f statedFailure) HasEffectUnknown() bool         { return f.unknown }

func stated(retry failure.RetryPolicy, unknown bool, cause error) statedFailure {
	return statedFailure{error: errors.New("stated"), retry: retry, unknown: unknown, cause: cause}
}

func TestInvokePreservesFailureRecoveryConstraints(t *testing.T) {
	lookup := stated(failure.LookupFirst, false, nil)
	unknown := stated(failure.Retryable, true, nil)
	refusal := stated(failure.NotRetryable, false, nil)
	tests := []struct {
		name    string
		err     error
		retry   failure.RetryPolicy
		unknown bool
	}{
		{"committed, lookup first", lookup, failure.LookupFirst, false},
		{"unknown, not an ExecutionError", unknown, failure.LookupFirst, true},
		{"lookup first behind a refusal", stated(failure.NotRetryable, false, fmt.Errorf("wrapped: %w", lookup)), failure.LookupFirst, false},
		{"unknown deep under a known failure", stated(failure.Retryable, false, fmt.Errorf("wrapped: %w", unknown)), failure.LookupFirst, true},
		{"unknown on a joined branch", errors.Join(errors.New("first"), refusal, fmt.Errorf("second: %w", unknown)), failure.LookupFirst, true},
		{"lookup first on a joined branch", errors.Join(refusal, lookup), failure.LookupFirst, false},
		{"inner refusal does not weaken", refusal, failure.Retryable, false},
		{"plain error unchanged", errors.New("plain"), failure.Retryable, false},
		{"timeout keeps the constraint", fmt.Errorf("%w: %w", context.DeadlineExceeded, lookup), failure.LookupFirst, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invoker := Invoker{World: commandWorld(), Authorizer: ReferenceAuthorizer{}, Executor: fakeExecutor{err: tt.err}}
			_, err := invoker.Invoke(context.Background(), request())
			var outer *ExecutionError
			if !errors.As(err, &outer) {
				t.Fatalf("error is not ExecutionError: %v", err)
			}
			wantCode := "COMMAND_EXECUTION_FAILED"
			if errors.Is(tt.err, context.DeadlineExceeded) {
				wantCode = "TIMEOUT"
			}
			if outer.Code != wantCode || outer.Retryable() != tt.retry || outer.HasEffectUnknown() != tt.unknown {
				t.Fatalf("code=%s retryable=%s unknown=%t, want %s %s %t",
					outer.Code, outer.Retryable(), outer.HasEffectUnknown(), wantCode, tt.retry, tt.unknown)
			}
		})
	}
}
