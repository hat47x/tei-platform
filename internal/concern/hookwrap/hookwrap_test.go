package hookwrap

import (
	"context"
	"errors"
	"testing"

	"tei/internal/concern"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/hook"
)

// fakeBody is an existing hook body the adapter wraps without changing it.
type fakeBody struct {
	runs    int
	callers []hook.Caller
	runErr  error
	onRun   func(context.Context)
}

func (b *fakeBody) Run(ctx context.Context, _ hook.Invocation) error {
	b.runs++
	if b.onRun != nil {
		b.onRun(ctx)
	}
	return b.runErr
}

// fakeCallingBody implements the calling contract, so the adapter must forward
// the caller rather than drop it.
type fakeCallingBody struct {
	fakeBody
	withCallerCalls int
}

func (b *fakeCallingBody) RunWithCaller(ctx context.Context, _ hook.Invocation, caller hook.Caller) error {
	b.withCallerCalls++
	b.callers = append(b.callers, caller)
	if b.onRun != nil {
		b.onRun(ctx)
	}
	return nil
}

// captureSink records what the plan emitted.
type captureSink struct{ records []concern.Record }

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}

func (s *captureSink) record(ID string) (concern.Record, bool) {
	for _, record := range s.records {
		if record.Contribution == ID {
			return record, true
		}
	}
	return concern.Record{}, false
}

type testHandler struct {
	observation concern.Observation
	err         error
}

func (h testHandler) Handle(context.Context, concern.Operation) (concern.Observation, error) {
	return h.observation, h.err
}

func contribution(kind concern.Kind, join concern.JoinPoint, role concern.Role, order int, required bool, handler concern.Handler) concern.Contribution {
	return concern.Contribution{
		ID:       string(kind),
		Kind:     kind,
		Join:     join,
		Role:     role,
		Order:    order,
		Required: required,
		Contract: "tei.concern/v1",
		Handler:  handler,
	}
}

func invocation() hook.Invocation {
	return hook.Invocation{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Phase:       "before-create",
		Reads:       map[core.CanonicalID]string{"sales.order.order_id": "ORD-1"},
	}
}

// unclassifiedProbe is an error that states no failure classification.
type unclassifiedProbe struct{}

func (unclassifiedProbe) Error() string { return "probe" }

func TestARefusedGuardStopsBeforeTheHookBodyRuns(t *testing.T) {
	body := &fakeBody{}
	sink := &captureSink{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: unclassifiedProbe{},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: sink})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runErr := adapter.Run(context.Background(), invocation())
	if runErr == nil {
		t.Fatal("Run() error = nil, want the guard refusal")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "CONCERN_HANDLER_ERROR" {
		t.Fatalf("failure code = %q, want CONCERN_HANDLER_ERROR for an unclassified guard failure", classified.FailureCode())
	}
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times after a refused guard, want 0", body.runs)
	}
	record, found := sink.record("inspection")
	if !found {
		t.Fatal("the refused guard left no record in the sink")
	}
	if record.Status != concern.StatusRefused {
		t.Fatalf("record status = %q, want %q", record.Status, concern.StatusRefused)
	}
}

func TestTheHookBodyRunsOnceAndObserversRunAfterIt(t *testing.T) {
	body := &fakeBody{}
	sink := &captureSink{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthentication, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			observation: concern.Observation{Code: "identity-resolved"},
		}),
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{
			observation: concern.Observation{Code: "counted", Counts: map[string]int64{"hooks": 1}},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: sink})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if runErr := adapter.Run(context.Background(), invocation()); runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if body.runs != 1 {
		t.Fatalf("the hook body ran %d times, want exactly 1", body.runs)
	}
	for _, ID := range []string{"authentication", "metrics"} {
		record, found := sink.record(ID)
		if !found {
			t.Fatalf("no record for %s", ID)
		}
		if record.Status != concern.StatusApplied {
			t.Fatalf("%s status = %q, want %q", ID, record.Status, concern.StatusApplied)
		}
	}
}

func TestTheHookBodyFailureIsReturnedUnchanged(t *testing.T) {
	body := &fakeBody{runErr: errors.New("body failed")}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runErr := adapter.Run(context.Background(), invocation())
	if runErr == nil {
		t.Fatal("Run() error = nil, want the body failure")
	}
	if runErr.Error() != body.runErr.Error() {
		t.Fatalf("Run() error = %v, want the body's own error %v", runErr, body.runErr)
	}
	if body.runs != 1 {
		t.Fatalf("the hook body ran %d times, want 1", body.runs)
	}
}

func TestTheCallerIsForwardedOnlyWhenTheBodyDeclaresTheCallingContract(t *testing.T) {
	calling := &fakeCallingBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(calling, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	caller := hook.Declared{Inner: nil}
	if runErr := adapter.RunWithCaller(context.Background(), invocation(), caller); runErr != nil {
		t.Fatalf("RunWithCaller() error = %v, want nil", runErr)
	}
	if calling.withCallerCalls != 1 {
		t.Fatalf("RunWithCaller reached the body %d times, want 1", calling.withCallerCalls)
	}
	if len(calling.callers) != 1 {
		t.Fatalf("the caller was forwarded %d times, want 1", len(calling.callers))
	}
	if calling.runs != 0 {
		t.Fatal("RunWithCaller fell back to Run on a body that declares the calling contract")
	}
}

func TestAHookBodyWithoutTheCallingContractUsesRun(t *testing.T) {
	body := &fakeBody{}
	plan := concern.Plan{}
	adapter, err := New(body, concern.Engine{Plan: plan})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if runErr := adapter.RunWithCaller(context.Background(), invocation(), hook.Declared{}); runErr != nil {
		t.Fatalf("RunWithCaller() error = %v, want nil", runErr)
	}
	if body.runs != 1 {
		t.Fatalf("the hook body ran %d times, want 1", body.runs)
	}
}

func TestTheAdapterRefusesARequiredRecordWithoutASink(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	_, err = New(body, concern.Engine{Plan: plan})
	if err == nil {
		t.Fatal("New() error = nil, want a refusal: a required record with no sink would be dropped")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_RECORD_SINK_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_SINK_UNAVAILABLE", classified.FailureCode())
	}
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times, want 0", body.runs)
	}
}

func TestTheAdapterRefusesAMissingHookBody(t *testing.T) {
	_, err := New(nil, concern.Engine{})
	if err == nil {
		t.Fatal("New(nil) error = nil, want a refusal")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE", classified.FailureCode())
	}
}

func TestTheAdapterRefusesAnAuthorizationContribution(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	_, err = New(body, concern.Engine{Plan: plan})
	if err == nil {
		t.Fatal("New() error = nil, want an authorization conflict: a hook phase does not own the authorization decision")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_AUTHORIZATION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_AUTHORIZATION_CONFLICT", classified.FailureCode())
	}
}
