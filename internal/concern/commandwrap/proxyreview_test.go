package commandwrap

import (
	"context"
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

// R1: the Executor composition places the concern plan inside the existing
// command boundary, which already owns the authorization decision. A plan with an
// authorization contribution would make a second decision; Compose must refuse it
// exactly as WrapInvoker does.
func TestR1ComposeRefusesAPlanWithAnAuthorizationContribution(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		Authorizer: command.ReferenceAuthorizer{},
		Executor:   &fakeExecutor{result: declaredEffect()},
	}
	invoke, err := Compose(inner, concern.Engine{Plan: plan})
	if err == nil {
		t.Fatal("Compose() accepted an authorization contribution: the wrapped command boundary already decides authorization")
	}
	if invoke != nil {
		t.Fatal("Compose returned a callable boundary for a refused composition")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_AUTHORIZATION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_AUTHORIZATION_CONFLICT", classified.FailureCode())
	}
}

// R2: a required record with no sink has nowhere to go. The command boundary
// returns command.Result and drops the concern records, so the composition must
// refuse before running rather than silently lose the evidence.
func TestR2ARequiredRecordWithoutASinkIsRefusedByEveryCommandComposition(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{
			observation: concern.Observation{Code: "audited"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	// WrapInvoker (outer composition).
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	if invoke, wrapErr := WrapInvoker(inner, concern.Engine{Plan: plan}); wrapErr == nil {
		t.Fatal("WrapInvoker() accepted a required record without a sink")
	} else if classified, ok := failure.AsFailure(wrapErr); !ok || classified.FailureCode() != "CONCERN_RECORD_SINK_UNAVAILABLE" {
		t.Fatalf("WrapInvoker() failure = %v, want CONCERN_RECORD_SINK_UNAVAILABLE", wrapErr)
	} else if invoke != nil {
		t.Fatal("WrapInvoker returned a callable boundary for a refused composition")
	}

	// Compose (Executor composition).
	if invoke, composeErr := Compose(inner, concern.Engine{Plan: plan}); composeErr == nil {
		t.Fatal("Compose() accepted a required record without a sink")
	} else if classified, ok := failure.AsFailure(composeErr); !ok || classified.FailureCode() != "CONCERN_RECORD_SINK_UNAVAILABLE" {
		t.Fatalf("Compose() failure = %v, want CONCERN_RECORD_SINK_UNAVAILABLE", composeErr)
	} else if invoke != nil {
		t.Fatal("Compose returned a callable boundary for a refused composition")
	}

	// Direct Executor.
	next := &fakeExecutor{result: declaredEffect()}
	executor := Executor{Next: next, Engine: concern.Engine{Plan: plan}}
	if _, executeErr := executor.Execute(t.Context(), request()); executeErr == nil {
		t.Fatal("Executor.Execute() accepted a required record without a sink")
	} else if classified, ok := failure.AsFailure(executeErr); !ok || classified.FailureCode() != "CONCERN_RECORD_SINK_UNAVAILABLE" {
		t.Fatalf("Executor.Execute() failure = %v, want CONCERN_RECORD_SINK_UNAVAILABLE", executeErr)
	}
	if next.calls != 0 {
		t.Fatalf("the wrapped executor ran %d times, want 0", next.calls)
	}
}

// R2 responsibility boundary: a sink that exists keeps the composition working,
// so the refusal above is about a missing channel, not about required records in
// general.
func TestR2ARequiredRecordWithASinkStillRuns(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{
			observation: concern.Observation{Code: "audited"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	sink := &captureSink{}
	next := &fakeExecutor{result: declaredEffect()}
	executor := Executor{Next: next, Engine: concern.Engine{Plan: plan, Sink: sink}}
	if _, executeErr := executor.Execute(t.Context(), request()); executeErr != nil {
		t.Fatalf("Executor.Execute() error = %v, want nil", executeErr)
	}
	if next.calls != 1 {
		t.Fatalf("the wrapped executor ran %d times, want 1", next.calls)
	}
	if len(sink.records) != 1 {
		t.Fatalf("sink received %d records, want 1", len(sink.records))
	}
}

// captureSink records the plan's records for the responsibility-boundary test.
type captureSink struct{ records []concern.Record }

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}

func TestR4ATypedNilWrappedExecutorIsRefused(t *testing.T) {
	var next *fakeExecutor
	executor := Executor{Next: next}
	_, err := executor.Execute(t.Context(), request())
	if err == nil {
		t.Fatal("Execute() error = nil, want a missing-executor refusal")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "COMMAND_EXECUTOR_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want COMMAND_EXECUTOR_UNAVAILABLE", classified.FailureCode())
	}
}
