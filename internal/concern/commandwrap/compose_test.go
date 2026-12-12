package commandwrap

import (
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

func transactionalContribution() concern.Contribution {
	return contribution(concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{})
}

// F7 (#8328): the reference tool used to assemble command.Invoker by hand, which
// skipped the checks Compose makes. An authorization contribution is refused
// before the boundary runs: the existing invoker already owns that decision.
func TestComposeRefusesAnAuthorizationContribution(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{Executor: command.ReferenceExecutor{}}
	invoke, err := Compose(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err == nil {
		t.Fatal("Compose() accepted an authorization contribution")
	}
	if invoke != nil {
		t.Fatal("Compose() returned a callable boundary with a refused composition")
	}
	classified, ok := failure.AsFailure(err)
	if !ok || classified.FailureCode() != "CONCERN_AUTHORIZATION_CONFLICT" {
		t.Fatalf("failure = %v, want CONCERN_AUTHORIZATION_CONFLICT", err)
	}
}

func TestComposeRefusesATwoTransactionComposition(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{transactionalContribution()})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	innerUnit := &fakeUnitOfWork{}
	engineUnit := &fakeUnitOfWork{}
	inner := command.Invoker{
		Authorizer: command.ReferenceAuthorizer{},
		Executor:   &fakeExecutor{result: declaredEffect()},
		UnitOfWork: innerUnit,
	}
	invoke, err := Compose(inner, concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{Next: engineUnit}})
	if err == nil {
		t.Fatal("Compose() error = nil, want a transaction conflict")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_TRANSACTION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_CONFLICT", classified.FailureCode())
	}
	if invoke != nil {
		t.Fatal("Compose returned a callable boundary for a refused composition")
	}
	if innerUnit.begins != 0 || engineUnit.begins != 0 {
		t.Fatalf("a transaction began during composition: inner=%d engine=%d, want 0/0", innerUnit.begins, engineUnit.begins)
	}
}

func TestComposeRefusesATransactionPlanWithoutAnEngineUnitOfWork(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{transactionalContribution()})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, err := Compose(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err == nil {
		t.Fatal("Compose() error = nil, want a transaction-unavailable refusal")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_TRANSACTION_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_UNAVAILABLE", classified.FailureCode())
	}
	if invoke != nil {
		t.Fatal("Compose returned a callable boundary for a refused composition")
	}
}

func TestComposeKeepsTheExistingBoundaryForAPlanWithoutATransaction(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	innerUnit := &fakeUnitOfWork{}
	inner := command.Invoker{
		Authorizer: command.ReferenceAuthorizer{},
		Executor:   &fakeExecutor{result: declaredEffect()},
		UnitOfWork: innerUnit,
	}
	invoke, err := Compose(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("Compose() error = %v, want nil", err)
	}
	if invoke == nil {
		t.Fatal("Compose returned no callable boundary")
	}
	if inner.UnitOfWork == nil {
		t.Fatal("Compose changed the caller's invoker value")
	}
	if innerUnit.begins != 0 {
		t.Fatalf("transaction began %d times during composition, want 0", innerUnit.begins)
	}
}
