package securityguard

import (
	"context"
	"errors"
	"testing"

	"tei/internal/concern"
	"tei/internal/failure"
)

// The review asked whether an unclassified adapter failure may be warned through
// by an optional guard. The answer is fail-closed: the judgement is unknown, so
// the failure carries effect-unknown and lookup-first and an optional guard stops
// rather than continuing as if the adapter had allowed the request.
func TestB3AnUnclassifiedAdapterFailureIsUncertainAndStopsAnOptionalGuard(t *testing.T) {
	adapter := &stubAdapter{err: errors.New("probe")}
	guard := Authentication(adapter, authenticationCapability, "authenticated", loginInput)
	_, err := guard.Handle(context.Background(), operation(nil))
	if err == nil {
		t.Fatal("Handle() error = nil, want the adapter failure")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if !classified.HasEffectUnknown() {
		t.Fatal("HasEffectUnknown = false, want true for an unclassified adapter failure")
	}
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}

	plan, resolveErr := concern.Resolve([]concern.Contribution{
		{
			ID:       "authentication",
			Kind:     concern.KindAuthentication,
			Join:     concern.JoinBeforeEffect,
			Role:     concern.RoleGuard,
			Order:    0,
			Required: false,
			Contract: "tei.concern/v1",
			Handler:  guard,
		},
	})
	if resolveErr != nil {
		t.Fatalf("Resolve() error = %v", resolveErr)
	}
	base := &countingBase{}
	engine := concern.Engine{Plan: plan}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "read/orders"}, base.run)
	if runErr == nil {
		t.Fatal("Run() error = nil, want a stop: an unknown judgement is not a warning")
	}
	if base.calls != 0 {
		t.Fatalf("the protected operation ran %d times, want 0", base.calls)
	}
	record, found := recordFor(result, "authentication")
	if !found || record.Status != concern.StatusFailed {
		t.Fatalf("authentication record = %+v (found=%v), want failed", record, found)
	}
}

// countingBase counts the protected operation calls.
type countingBase struct{ calls int }

func (b *countingBase) run(context.Context) (concern.Outcome, error) {
	b.calls++
	return concern.Outcome{}, nil
}

// recordFor finds a record by contribution ID.
func recordFor(result concern.Result, contribution string) (concern.Record, bool) {
	for _, record := range result.Records {
		if record.Contribution == contribution {
			return record, true
		}
	}
	return concern.Record{}, false
}
