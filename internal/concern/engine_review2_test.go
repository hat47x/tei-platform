package concern

import (
	"context"
	"testing"

	"tei/internal/failure"
)

func TestAnOptionalGuardWithAnUnclassifiedFailureStopsInsteadOfWarning(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	guard := &testHandler{err: errProbe()}
	plan := mustResolve(t,
		contribution("optional-check", KindInspection, JoinBeforeEffect, RoleGuard, 0, false, guard),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, &testHandler{}),
	)
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: an unclassified failure is not a warning")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure", got)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times after an unclassified optional guard failure, want 0", base.calls)
	}
	record := recordByID(t, result, "optional-check")
	if record.Status != StatusFailed {
		t.Fatalf("record status = %q, want %q: an unclassified crash is not a pass", record.Status, StatusFailed)
	}
}

func TestAnUndeclaredDeliveryWordKeepsTheUncertaintyOfTheHandlersFailure(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{err: partialFailure(), observation: Observation{Delivery: "maybe"}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, notification))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: the handler's failure may already have applied an effect")
	}
	if got := failureCode(t, err); got != "CONCERN_OBSERVER_UNRESOLVED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_UNRESOLVED", got)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true inherited from the handler's failure")
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	record := recordByID(t, result, "notification")
	if record.Code != "CONCERN_DELIVERY_INVALID" {
		t.Fatalf("record code = %q, want the contribution-level CONCERN_DELIVERY_INVALID", record.Code)
	}
	if record.Status != StatusFailed {
		t.Fatalf("record status = %q, want %q", record.Status, StatusFailed)
	}
}

func TestAnOptionalObserverWithAnUnclassifiedFailureStopsInsteadOfWarning(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{err: errProbe()}
	plan := mustResolve(t,
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, notification),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 1, false, &testHandler{}),
	)
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: an unclassified observer failure is not a warning")
	}
	if got := failureCode(t, err); got != "CONCERN_OBSERVER_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_FAILED", got)
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
}

func TestPlanDeclaresItsConcernKinds(t *testing.T) {
	plan := mustResolve(t,
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, &testHandler{}),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, &testHandler{}),
	)
	if !plan.Declares(KindInspection) || !plan.Declares(KindMetrics) {
		t.Fatal("Declares did not report a declared kind")
	}
	if plan.Declares(KindAuthorization) {
		t.Fatal("Declares reported an undeclared kind")
	}
	var empty Plan
	if empty.Declares(KindAudit) {
		t.Fatal("an empty plan reported a declared kind")
	}
}
