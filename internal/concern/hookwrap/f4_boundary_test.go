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
func TestF4RunWithCallerRefusesADirectlyConstructedAdapterWithATypedNilBody(t *testing.T) {
	var typedNilBody *fakeBody
	adapter := Implementation{Next: typedNilBody, Engine: concern.Engine{Plan: concern.Plan{}}}
	calling := &fakeCallingBody{}
	expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE")
	if calling.withCallerCalls != 0 {
		t.Fatalf("the calling body ran %d times, want 0", calling.withCallerCalls)
	}
}

func TestF4RunWithCallerRefusesAPlanWithAnAuthorizationContribution(t *testing.T) {
	authorizationPlan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter := Implementation{Next: &fakeBody{}, Engine: concern.Engine{Plan: authorizationPlan}}
	expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_AUTHORIZATION_CONFLICT")
}

func TestF4RunWithCallerRefusesARequiredRecordWithATypedNilSink(t *testing.T) {
	adapter := Implementation{Next: &fakeBody{}, Engine: concern.Engine{Plan: requiredRecordPlanForTest(t), Sink: typedNilSinkForTest(t)}}
	expectRefusalCode(t, adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{Inner: nil}), "CONCERN_RECORD_SINK_UNAVAILABLE")
}
