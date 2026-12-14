package commandwrap

import (
	"context"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// commandWorld is the same minimal World shape the command package's own tests
// use: one application, one record pattern, one capability that declares an
// update effect and one outcome. The concern adapter needs no other fixture; the
// existing boundary is the one under test.
func commandWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID: "sales.order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", TypeRef: "std.identifier"},
				},
			}},
			Capabilities: []semantic.Capability{{
				ID:       "sales.submit",
				Symbol:   "submit",
				Inputs:   []semantic.Parameter{{Name: "order", Type: "std.identifier"}},
				Outcomes: []semantic.Outcome{{Name: "submitted", Payload: "sales.order"}},
				Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
			}},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Data: "sales.order",
				Interaction: &application.Interaction{
					Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}},
					Commands: []application.InteractionCommand{{
						Capability: "sales.submit",
						Inputs:     []application.CommandInputBinding{{Name: "order", Attribute: "sales.order.order_id"}},
					}},
				},
			}},
		}},
	}
}

func commandRequest() command.Request {
	return command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Capability:  "sales.submit",
		Inputs:      map[string]string{"order": "ORD-1"},
	}
}

func submittedResult() command.Result {
	return command.Result{
		Outcome: &semantic.Outcome{Name: "submitted"},
		Effect:  &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
	}
}

// businessRefusal is a classified, clean refusal a guard can report.
type businessRefusal struct{ code string }

func (r businessRefusal) Error() string          { return r.code + ": refused" }
func (r businessRefusal) FailureCode() string    { return r.code }
func (r businessRefusal) FailureMessage() string { return "refused" }
func (r businessRefusal) FailureCause() error    { return nil }
func (r businessRefusal) Kind() failure.Kind     { return failure.BusinessRejection }
func (r businessRefusal) Retryable() failure.RetryPolicy {
	return failure.NotRetryable
}
func (r businessRefusal) HasEffectUnknown() bool { return false }

var _ failure.Failure = businessRefusal{}

func TestWrapInvokerAppliesGuardsAndObserversAroundTheExistingCommandBoundary(t *testing.T) {
	unit := &fakeUnitOfWork{}
	next := &fakeExecutor{result: submittedResult()}
	inspection := &countingHandler{inner: testHandler{observation: concern.Observation{Code: "inputs-ok"}}}
	audit := &countingHandler{inner: testHandler{observation: concern.Observation{Code: "audited"}}}
	metrics := &countingHandler{inner: testHandler{observation: concern.Observation{Code: "counted", Counts: map[string]int64{"commands": 1}}}}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, inspection),
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, audit),
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 1, false, metrics),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   next,
		UnitOfWork: unit,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("WrapInvoker() error = %v", err)
	}
	result, err := invoke(context.Background(), commandRequest())
	if err != nil {
		t.Fatalf("Invoke() error = %v, want nil", err)
	}
	if next.calls != 1 {
		t.Fatalf("the existing executor ran %d times, want 1", next.calls)
	}
	// The existing boundary's own transaction is the one that ran: the concern
	// chain did not open a second one.
	if unit.begins != 1 || unit.commits != 1 || unit.rollbacks != 0 {
		t.Fatalf("transaction begins=%d commits=%d rollbacks=%d, want 1/1/0 from the existing boundary", unit.begins, unit.commits, unit.rollbacks)
	}
	if result.AuthorizationMode == "" {
		t.Fatal("the existing boundary's authorization mode was lost")
	}
	if result.Outcome == nil || result.Outcome.Name != "submitted" {
		t.Fatalf("the executor's outcome was changed: %+v", result.Outcome)
	}
	if result.Effect == nil || result.Effect.Data != "sales.order" {
		t.Fatalf("the executor's effect was changed: %+v", result.Effect)
	}
	if inspection.calls != 1 || audit.calls != 1 || metrics.calls != 1 {
		t.Fatalf("contribution calls: inspection=%d audit=%d metrics=%d, want 1/1/1", inspection.calls, audit.calls, metrics.calls)
	}
}

func TestWrapInvokerGuardRefusalHappensBeforeTheWrappedEffectAndTheTransaction(t *testing.T) {
	unit := &fakeUnitOfWork{}
	next := &fakeExecutor{result: submittedResult()}
	guard := &testHandler{err: businessRefusal{code: "TEST_REFUSAL"}}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, guard),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   next,
		UnitOfWork: unit,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("WrapInvoker() error = %v", err)
	}
	_, err = invoke(context.Background(), commandRequest())
	if err == nil {
		t.Fatal("Invoke() error = nil, want the guard refusal")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure code = %q, want CONCERN_GUARD_REFUSED: the existing boundary must not re-classify a guard refusal", classified.FailureCode())
	}
	if classified.Kind() != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want business rejection", classified.Kind())
	}
	if next.calls != 0 {
		t.Fatalf("the existing executor ran %d times after a guard refusal, want 0", next.calls)
	}
	if unit.begins != 0 {
		t.Fatalf("the transaction began %d times after a guard refusal, want 0", unit.begins)
	}
}

// recordedAuthorizer records that the existing boundary's authorization
// decision ran before the concern transaction opened.
type recordedAuthorizer struct {
	authorized bool
}

func (a *recordedAuthorizer) Authorize(context.Context, command.Request) error {
	a.authorized = true
	return nil
}

func TestExecutorCompositionOpensTheTransactionAfterTheExistingInvokerChecks(t *testing.T) {
	unit := &fakeUnitOfWork{}
	authorizer := &recordedAuthorizer{}
	unit.onBegin = func() {
		if !authorizer.authorized {
			t.Error("the transaction opened before the existing boundary's authorization decision")
		}
	}
	next := &fakeExecutor{result: submittedResult()}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   Executor{Next: next, Engine: concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{Next: unit}, Sink: &captureSink{}}},
		UnitOfWork: nil,
		Authorizer: authorizer,
	}
	result, err := inner.Invoke(context.Background(), commandRequest())
	if err != nil {
		t.Fatalf("Invoke() error = %v, want nil", err)
	}
	if next.calls != 1 {
		t.Fatalf("the existing executor ran %d times, want 1", next.calls)
	}
	if unit.begins != 1 || unit.commits != 1 || unit.rollbacks != 0 {
		t.Fatalf("transaction begins=%d commits=%d rollbacks=%d, want 1/1/0", unit.begins, unit.commits, unit.rollbacks)
	}
	if result.Outcome == nil || result.Outcome.Name != "submitted" {
		t.Fatalf("the executor's outcome was changed: %+v", result.Outcome)
	}
}

func TestWrapInvokerRefusesATransactionPlanEvenWhenTheBoundaryHasNoTransaction(t *testing.T) {
	unit := &fakeUnitOfWork{}
	next := &fakeExecutor{result: submittedResult()}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   next,
		UnitOfWork: nil,
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{Next: unit}})
	if err == nil {
		t.Fatal("WrapInvoker() error = nil, want a transactional composition refusal: Begin must not run before the boundary's authorization")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_TRANSACTION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_CONFLICT", classified.FailureCode())
	}
	if invoke != nil {
		t.Fatal("WrapInvoker returned a callable boundary for a refused composition")
	}
	if unit.begins != 0 {
		t.Fatalf("transaction began %d times, want 0", unit.begins)
	}
}
