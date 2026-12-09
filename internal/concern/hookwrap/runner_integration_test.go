package hookwrap

import (
	"context"
	"errors"
	"testing"

	"tei/internal/application"
	"tei/internal/concern"
	"tei/internal/failure"
	"tei/internal/hook"
	"tei/internal/ir"
)

// hookWorld declares one record pattern with a hook in the before-create phase.
// The concern adapter is wrapped around the hook body, so the existing
// hook.Runner resolves the phase and applies the declaration exactly as it does
// for any other body.
func hookWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID: "order_entry",
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Interaction: &application.Interaction{
					Hooks: []application.Hook{{
						Phase: "before-create",
					}},
				},
			}},
		}},
	}
}

// classifiedRefusal is a classified reference refusal the guard reports.
type classifiedRefusal struct{ code string }

func (r classifiedRefusal) Error() string                  { return r.code + ": refused" }
func (r classifiedRefusal) FailureCode() string            { return r.code }
func (r classifiedRefusal) FailureMessage() string         { return "refused" }
func (r classifiedRefusal) FailureCause() error            { return nil }
func (r classifiedRefusal) Kind() failure.Kind             { return failure.BusinessRejection }
func (r classifiedRefusal) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r classifiedRefusal) HasEffectUnknown() bool         { return false }

var _ failure.Failure = classifiedRefusal{}

func hookInvocation() hook.Invocation {
	return hook.Invocation{
		Application: "order_entry",
		Pattern:     "order_entry.order_record",
		Phase:       "before-create",
	}
}

func TestTheConcernAdapterRunsUnderTheExistingHookRunner(t *testing.T) {
	body := &fakeBody{}
	sink := &captureSink{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthentication, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			observation: concern.Observation{Code: "identity-resolved"},
		}),
		contribution(concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{
			observation: concern.Observation{Code: "counted"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: sink})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := hook.Runner{World: hookWorld(), Implementation: adapter}
	if runErr := runner.Run(context.Background(), hookInvocation()); runErr != nil {
		t.Fatalf("Runner.Run() error = %v, want nil", runErr)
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
			t.Fatalf("%s status = %q, want applied", ID, record.Status)
		}
	}
}

func TestARefusedGuardIsReportedThroughTheExistingHookRunner(t *testing.T) {
	body := &fakeBody{}
	sink := &captureSink{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: classifiedRefusal{code: "HOOK_INSPECTION_REFUSED"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: sink})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := hook.Runner{World: hookWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), hookInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the guard refusal")
	}
	// The existing hook runner wraps a refusal as HOOK_REJECTED; the guard's own
	// refusal is the cause and keeps its classification.
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "HOOK_REJECTED" {
		t.Fatalf("failure code = %q, want HOOK_REJECTED from the existing runner", classified.FailureCode())
	}
	// The existing hook runner classifies HOOK_REJECTED as a technical failure;
	// the adapter does not change that. The guard's own classification stays on
	// the cause, which is where a caller that needs the reason looks.
	if classified.Kind() != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want the existing runner's technical classification", classified.Kind())
	}
	var concernErr *concern.Error
	if !errors.As(runErr, &concernErr) {
		t.Fatalf("the guard refusal is not in the cause chain: %v", runErr)
	}
	if concernErr.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("cause code = %q, want CONCERN_GUARD_REFUSED", concernErr.FailureCode())
	}
	if concernErr.Kind() != failure.BusinessRejection {
		t.Fatalf("cause kind = %q, want the guard's own business rejection", concernErr.Kind())
	}
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times after a refused guard, want 0", body.runs)
	}
	record, found := sink.record("inspection")
	if !found {
		t.Fatal("the refused guard left no record in the sink")
	}
	if record.Status != concern.StatusRefused {
		t.Fatalf("record status = %q, want refused", record.Status)
	}
}
