package concern

import (
	"context"
	"testing"

	"tei/internal/failure"
)

func TestAnOptionalObserverWhoseEffectMayBeUnknownStopsTheChain(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{err: partialFailure()}
	plan := mustResolve(t,
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, notification),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 1, false, &testHandler{}),
	)
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: an optional observer whose effect may be unknown is not a warning")
	}
	if got := failureCode(t, err); got != "CONCERN_OBSERVER_UNRESOLVED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_UNRESOLVED", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true")
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
	record := recordByID(t, result, "notification")
	if record.Status != StatusFailed {
		t.Fatalf("notification record status = %q, want %q", record.Status, StatusFailed)
	}
	if !record.EffectUnknown {
		t.Fatal("notification record EffectUnknown = false, want true")
	}
	if metrics := recordByID(t, result, "metrics"); metrics.Status != StatusNotReached {
		t.Fatalf("metrics record status = %q, want %q", metrics.Status, StatusNotReached)
	}
}

func TestARequiredObserverMessageSaysToLookUpTheObservationNotResendTheOperation(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t, contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, &testHandler{err: errProbe()}))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the required observer failure")
	}
	message := err.Error()
	if !contains(message, "look up the observation") {
		t.Fatalf("failure message %q does not tell the caller to look the observation up", message)
	}
	if !contains(message, "do not resend the operation") {
		t.Fatalf("failure message %q does not warn against resending the operation", message)
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
