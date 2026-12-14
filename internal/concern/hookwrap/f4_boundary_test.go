package hookwrap

import (
	"context"
	"testing"

	"tei/internal/concern"
	"tei/internal/hook"
)

// F4 (#8328): the exported Implementation struct can also be built without New
// and called through RunWithCaller. The run path must apply the same checks
// (body, authorization, required-record sink) and must not call the body.
//
// The typed-nil case is checked through both entry points. The body it wraps
// is a value that would panic if called, so "refused" and "not called" are the
// same observation here.
func TestF4RunWithCallerRefusesADirectlyConstructedAdapterWithATypedNilBody(t *testing.T) {
	var typedNilBody *fakeBody
	adapter := Implementation{Next: typedNilBody, Engine: concern.Engine{Plan: concern.Plan{}}}
	expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE")
	expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE")
}

// The refusal cases below pass an actual calling body as Next, so the body
// call counters show whether the refusal happened before the boundary ran.
func TestF4RunWithCallerRefusesAPlanWithAnAuthorizationContribution(t *testing.T) {
	authorizationPlan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	calling := &fakeCallingBody{}
	adapter := Implementation{Next: calling, Engine: concern.Engine{Plan: authorizationPlan}}
	expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_AUTHORIZATION_CONFLICT")
	expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_AUTHORIZATION_CONFLICT")
	if calling.withCallerCalls != 0 || calling.runs != 0 {
		t.Fatalf("the body ran RunWithCaller=%d Run=%d times, want 0/0", calling.withCallerCalls, calling.runs)
	}
}

// A required record needs a usable channel. Both a plain nil sink and a typed
// nil sink are refused, and the contrast case with a real sink runs the body
// exactly once so the test cannot pass by refusing every composition.
func TestF4RunWithCallerRefusesARequiredRecordWithATypedNilSink(t *testing.T) {
	plan := requiredRecordPlanForTest(t)
	for _, testCase := range []struct {
		name string
		sink concern.Sink
	}{
		{name: "plain nil sink", sink: nil},
		{name: "typed nil sink", sink: typedNilSinkForTest(t)},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			calling := &fakeCallingBody{}
			adapter := Implementation{Next: calling, Engine: concern.Engine{Plan: plan, Sink: testCase.sink}}
			expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_RECORD_SINK_UNAVAILABLE")
			expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_RECORD_SINK_UNAVAILABLE")
			if calling.withCallerCalls != 0 || calling.runs != 0 {
				t.Fatalf("the body ran RunWithCaller=%d Run=%d times, want 0/0", calling.withCallerCalls, calling.runs)
			}
		})
	}
}

// Positive contrast: the same required-record plan with a usable sink runs the
// calling body once through RunWithCaller.
func TestF4ARequiredRecordPlanWithAUsableSinkRunsTheCallingBodyOnce(t *testing.T) {
	plan := requiredRecordPlanForTest(t)
	calling := &fakeCallingBody{}
	sink := &captureSink{}
	adapter := Implementation{Next: calling, Engine: concern.Engine{Plan: plan, Sink: sink}}
	if err := adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}); err != nil {
		t.Fatalf("RunWithCaller() error = %v, want nil", err)
	}
	if calling.withCallerCalls != 1 {
		t.Fatalf("the calling body ran %d times, want 1", calling.withCallerCalls)
	}
	if len(sink.records) == 0 {
		t.Fatal("the required record was not emitted to the configured sink")
	}
}
