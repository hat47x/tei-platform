package commandwrap

import (
	"context"
	"errors"
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

type countingUnit struct{ committed int }
type countingTransaction struct{ unit *countingUnit }

func (u *countingUnit) Begin(context.Context) (concern.Transaction, error) {
	return countingTransaction{u}, nil
}
func (t countingTransaction) Commit(context.Context) error   { t.unit.committed++; return nil }
func (t countingTransaction) Rollback(context.Context) error { return nil }

// The save committed and only its required audit record was lost. The answer must
// neither invite a resend, which would save twice, nor record a refusal.
func TestAKnownCommitWithoutItsAuditRecordIsLookedUpNotResent(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution(concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{observation: concern.Observation{Code: "audited"}}),
	})
	if err != nil {
		t.Fatal(err)
	}
	unit := &countingUnit{}
	lifecycle := command.NewLifecycle()
	invoker := command.LifecycleInvoker{Lifecycle: lifecycle, Invoker: command.Invoker{
		World:      commandWorld(),
		Authorizer: command.ReferenceAuthorizer{},
		Executor: Executor{Next: &fakeExecutor{result: declaredEffect()}, Engine: concern.Engine{
			Plan: plan, UnitOfWork: unit,
			Sink: concern.SinkFunc(func(context.Context, []concern.Record) error { return errors.New("sink down") }),
		}},
	}}
	_, runErr := invoker.Invoke(context.Background(), commandRequest(), command.DispatchOptions{CommandID: "c", Owner: "a", Generation: 1})
	classified, ok := failure.AsFailure(runErr)
	if !ok || unit.committed != 1 {
		t.Fatalf("error=%v committed=%d, want one commit and a classified failure", runErr, unit.committed)
	}
	if classified.Retryable() != failure.LookupFirst || command.EffectMayBeUnknown(runErr) || !command.MustLookUp(runErr) {
		t.Fatalf("retry=%s unknown=%v, want lookup_first for a known effect", classified.Retryable(), command.EffectMayBeUnknown(runErr))
	}
	if attempt, _ := lifecycle.Attempt("c"); attempt.Stage != command.StageUnknown {
		t.Fatalf("stage=%s outcome=%s, want it left to a lookup", attempt.Stage, attempt.Outcome)
	}
}
