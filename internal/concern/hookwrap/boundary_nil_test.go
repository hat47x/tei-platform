package hookwrap

import (
	"context"
	"testing"

	"tei/internal/concern"
	"tei/internal/failure"
)

func typedNilSinkForTest(t *testing.T) concern.Sink {
	t.Helper()
	var typedNil *captureSink
	var sink concern.Sink = typedNil
	if sink == nil {
		t.Fatal("the test fixture did not produce a typed nil interface")
	}
	return sink
}

func requiredRecordPlanForTest(t *testing.T) concern.Plan {
	t.Helper()
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	return plan
}

func expectRefusalCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want %s", want)
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != want {
		t.Fatalf("failure code = %q, want %q", classified.FailureCode(), want)
	}
}

// B1: hookwrap.New refuses an ordinary nil sink for a required record, but a
// typed nil sink passes the plain nil check while the engine treats it as no
// sink. The hook contract has no return channel, so the required record would be
// dropped.
func TestB1HookwrapRefusesATypedNilSink(t *testing.T) {
	plan := requiredRecordPlanForTest(t)
	_, err := New(&fakeBody{}, concern.Engine{Plan: plan, Sink: typedNilSinkForTest(t)})
	expectRefusalCode(t, err, "CONCERN_RECORD_SINK_UNAVAILABLE")
}

// B2: the exported Implementation struct can be built without New. The run path
// must apply the same checks, so a direct construction cannot bypass them.
func TestB2ADirectlyConstructedHookWrapCannotBypassTheChecks(t *testing.T) {
	plan := requiredRecordPlanForTest(t)

	// Direct struct with a typed nil body: the run path must refuse before the
	// body is called (a nil pointer body would panic).
	var typedNilBody *fakeBody
	adapter := Implementation{Next: typedNilBody, Engine: concern.Engine{Plan: concern.Plan{}}}
	expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE")

	// Direct struct with a valid body, required record, typed nil sink.
	body := &fakeBody{}
	adapter = Implementation{Next: body, Engine: concern.Engine{Plan: plan, Sink: typedNilSinkForTest(t)}}
	expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_RECORD_SINK_UNAVAILABLE")
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times, want 0: the check must run before it", body.runs)
	}

	// Direct struct with an authorization plan: the same second-authority refusal
	// applies even without New.
	authorizationPlan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter = Implementation{Next: &fakeBody{}, Engine: concern.Engine{Plan: authorizationPlan}}
	expectRefusalCode(t, adapter.Run(context.Background(), invocation()), "CONCERN_AUTHORIZATION_CONFLICT")
}

// B2 control: a valid direct construction still runs.
func TestB2AValidDirectlyConstructedHookWrapStillRuns(t *testing.T) {
	body := &fakeBody{}
	adapter, err := New(body, concern.Engine{})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter = Implementation{Next: adapter.Next, Engine: adapter.Engine}
	if runErr := adapter.Run(context.Background(), invocation()); runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if body.runs != 1 {
		t.Fatalf("the hook body ran %d times, want 1", body.runs)
	}
}
