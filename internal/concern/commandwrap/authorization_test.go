package commandwrap

import (
	"testing"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

func TestWrapInvokerRefusesAnAuthorizationContribution(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthorization, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err == nil {
		t.Fatal("WrapInvoker() error = nil, want an authorization conflict: the wrapped boundary already owns the authorization decision")
	}
	classified, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v implements no failure contract", err)
	}
	if classified.FailureCode() != "CONCERN_AUTHORIZATION_CONFLICT" {
		t.Fatalf("failure code = %q, want CONCERN_AUTHORIZATION_CONFLICT", classified.FailureCode())
	}
	if invoke != nil {
		t.Fatal("WrapInvoker returned a callable boundary for a refused composition")
	}
}

func TestWrapInvokerAcceptsAuthenticationAndInspectionGuards(t *testing.T) {
	plan, err := concern.Resolve([]concern.Contribution{
		contribution(concern.KindAuthentication, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{}),
		contribution(concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 1, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	inner := command.Invoker{Authorizer: command.ReferenceAuthorizer{}}
	invoke, err := WrapInvoker(inner, concern.Engine{Plan: plan, Sink: &captureSink{}})
	if err != nil {
		t.Fatalf("WrapInvoker() error = %v, want nil", err)
	}
	if invoke == nil {
		t.Fatal("WrapInvoker returned no callable boundary")
	}
}
