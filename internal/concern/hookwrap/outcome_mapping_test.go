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

// mappedWorld declares a record pattern whose before-create hook is allowed to
// answer one of the vocabulary names.
func mappedWorld() ir.World {
	return ir.World{
		Applications: []application.Application{{
			ID: "order_entry",
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Interaction: &application.Interaction{
					Hooks: []application.Hook{{Phase: "before-create"}},
				},
			}},
		}},
	}
}

func mappedInvocation() hook.Invocation {
	return hook.Invocation{Application: "order_entry", Pattern: "order_entry.order_record", Phase: "before-create"}
}

func TestACleanGuardRefusalCanBeMappedToADeclaredHookOutcome(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: classifiedRefusal{code: "REFERENCE_INSPECTION_REFUSED"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter.RefusalOutcome = func(failureCode string) (string, bool) {
		if failureCode == "CONCERN_GUARD_REFUSED" {
			return "rule-rejected", true
		}
		return "", false
	}
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the hook's business outcome")
	}
	var notSatisfied *hook.NotSatisfied
	if !errors.As(runErr, &notSatisfied) {
		t.Fatalf("error %T %v is not a hook.NotSatisfied outcome: a clean refusal should be a declared outcome, not HOOK_REJECTED", runErr, runErr)
	}
	if notSatisfied.Outcome != "rule-rejected" {
		t.Fatalf("outcome = %q, want rule-rejected", notSatisfied.Outcome)
	}
	var concernErr *concern.Error
	if !errors.As(runErr, &concernErr) {
		t.Fatal("the chain's refusal is not in the cause chain")
	}
	if concernErr.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("cause code = %q, want CONCERN_GUARD_REFUSED", concernErr.FailureCode())
	}
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times after a refused guard, want 0", body.runs)
	}
}

func TestARefusalThatMayHaveAppliedAnEffectIsNeverMappedToAnOutcome(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAudit, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: &failure.PartialError{Code: "PROVIDER_PARTIAL", Message: "half applied"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter.RefusalOutcome = func(string) (string, bool) { return "rule-rejected", true }
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the refusal")
	}
	var notSatisfied *hook.NotSatisfied
	if errors.As(runErr, &notSatisfied) {
		t.Fatal("an uncertain refusal was mapped to a business outcome")
	}
	if !failure.EffectMayBeUnknown(runErr) {
		t.Fatal("EffectMayBeUnknown = false, want the uncertainty preserved")
	}
}

func TestATechnicalFailureIsNeverMappedToAnOutcome(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{err: errors.New("probe")}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter.RefusalOutcome = func(string) (string, bool) { return "rule-rejected", true }
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the guard failure")
	}
	var notSatisfied *hook.NotSatisfied
	if errors.As(runErr, &notSatisfied) {
		t.Fatal("an unclassified failure was mapped to a business outcome")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok || classified.FailureCode() != "HOOK_REJECTED" {
		t.Fatalf("failure = %v, want HOOK_REJECTED for a technical failure", runErr)
	}
}

func TestAVocabularyNameOutsideTheDeclaredListIsRefusedByTheRunner(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: classifiedRefusal{code: "REFERENCE_INSPECTION_REFUSED"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter.RefusalOutcome = func(string) (string, bool) { return "invented-by-the-plugin", true }
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the vocabulary refusal")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "HOOK_OUTCOME_UNDECLARED" {
		t.Fatalf("failure code = %q, want HOOK_OUTCOME_UNDECLARED: a mapping cannot widen the vocabulary", classified.FailureCode())
	}
	// The existing runner replaces the mapped outcome with its vocabulary
	// refusal, so the chain's own error is not reachable from the result. That
	// is the hook contract: a mapping cannot widen the declared vocabulary.
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times, want 0", body.runs)
	}
}

func TestWithoutAMappingACleanRefusalStaysTheChainsOwnError(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: classifiedRefusal{code: "REFERENCE_INSPECTION_REFUSED"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the refusal")
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok || classified.FailureCode() != "HOOK_REJECTED" {
		t.Fatalf("failure = %v, want HOOK_REJECTED without a mapping", runErr)
	}
	var concernErr *concern.Error
	if !errors.As(runErr, &concernErr) {
		t.Fatal("the chain's refusal is not reachable in the cause chain")
	}
}

func TestAConfigurationGapIsNeverMappedToAHookOutcome(t *testing.T) {
	body := &fakeBody{}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	// The plan declares a transaction and the engine has no unit of work: the
	// chain refuses before the hook body as a business rejection, but that is a
	// configuration gap, not a decision the hook made.
	adapter, err := New(body, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	adapter.RefusalOutcome = func(string) (string, bool) { return "rule-rejected", true }
	runner := hook.Runner{World: mappedWorld(), Implementation: adapter}
	runErr := runner.Run(context.Background(), mappedInvocation())
	if runErr == nil {
		t.Fatal("Runner.Run() error = nil, want the configuration refusal")
	}
	var notSatisfied *hook.NotSatisfied
	if errors.As(runErr, &notSatisfied) {
		t.Fatalf("a configuration gap was mapped to a hook outcome: %+v", notSatisfied)
	}
	var concernErr *concern.Error
	if !errors.As(runErr, &concernErr) {
		t.Fatal("the configuration refusal is not reachable in the cause chain")
	}
	if concernErr.FailureCode() != "CONCERN_TRANSACTION_UNAVAILABLE" {
		t.Fatalf("cause code = %q, want CONCERN_TRANSACTION_UNAVAILABLE", concernErr.FailureCode())
	}
	if body.runs != 0 {
		t.Fatalf("the hook body ran %d times, want 0", body.runs)
	}
}
