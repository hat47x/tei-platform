package concern

import (
	"context"
	"errors"
	"testing"

	"tei/internal/failure"
)

// testHandler is a handler that records the operations it saw and answers with a
// fixed observation and error.
type testHandler struct {
	calls       int
	observation Observation
	err         error
}

func (h *testHandler) Handle(context.Context, Operation) (Observation, error) {
	h.calls++
	return h.observation, h.err
}

func passingHandler() *testHandler { return &testHandler{} }

func contribution(ID string, kind Kind, join JoinPoint, role Role, order int, required bool, handler Handler) Contribution {
	return Contribution{
		ID:       ID,
		Kind:     kind,
		Join:     join,
		Role:     role,
		Order:    order,
		Required: required,
		Contract: "tei.concern/v1",
		Handler:  handler,
	}
}

func mustResolve(t *testing.T, contributions ...Contribution) Plan {
	t.Helper()
	plan, err := Resolve(contributions)
	if err != nil {
		t.Fatalf("Resolve() error = %v, want nil", err)
	}
	return plan
}

func failureCode(t *testing.T, err error) string {
	t.Helper()
	f, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v does not implement failure.Failure", err)
	}
	return f.FailureCode()
}

func TestResolveRefusesUndeclaredVocabulary(t *testing.T) {
	handler := passingHandler()
	cases := []struct {
		name         string
		contribution Contribution
		code         string
	}{
		{
			name:         "unknown kind",
			contribution: contribution("c1", Kind("teleportation"), JoinBeforeEffect, RoleGuard, 0, true, handler),
			code:         "CONCERN_KIND_UNKNOWN",
		},
		{
			name:         "unknown join point",
			contribution: contribution("c1", KindInspection, JoinPoint("inside-effect"), RoleGuard, 0, true, handler),
			code:         "CONCERN_JOIN_UNKNOWN",
		},
		{
			name:         "unknown role",
			contribution: contribution("c1", KindInspection, JoinBeforeEffect, Role("decorator"), 0, true, handler),
			code:         "CONCERN_ROLE_UNKNOWN",
		},
		{
			name:         "notification before an effect",
			contribution: contribution("c1", KindNotification, JoinBeforeEffect, RoleGuard, 0, true, handler),
			code:         "CONCERN_JOIN_KIND_INVALID",
		},
		{
			name:         "metrics before an effect",
			contribution: contribution("c1", KindMetrics, JoinBeforeEffect, RoleGuard, 0, true, handler),
			code:         "CONCERN_JOIN_KIND_INVALID",
		},
		{
			name:         "authorization after an effect",
			contribution: contribution("c1", KindAuthorization, JoinAfterEffect, RoleObserver, 0, true, handler),
			code:         "CONCERN_JOIN_KIND_INVALID",
		},
		{
			name:         "observer attached before an effect",
			contribution: contribution("c1", KindAudit, JoinBeforeEffect, RoleObserver, 0, false, handler),
			code:         "CONCERN_JOIN_ROLE_INVALID",
		},
		{
			name:         "guard attached after an effect",
			contribution: contribution("c1", KindAudit, JoinAfterEffect, RoleGuard, 0, true, handler),
			code:         "CONCERN_JOIN_ROLE_INVALID",
		},
		{
			name:         "non-transaction contribution as the boundary",
			contribution: contribution("c1", KindAudit, JoinTransaction, RoleBoundary, 0, true, handler),
			code:         "CONCERN_JOIN_KIND_INVALID",
		},
		{
			name:         "transaction contribution outside the boundary",
			contribution: contribution("c1", KindTransaction, JoinBeforeEffect, RoleGuard, 0, true, handler),
			code:         "CONCERN_JOIN_KIND_INVALID",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := Resolve([]Contribution{testCase.contribution})
			if err == nil {
				t.Fatalf("Resolve() accepted an inadmissible contribution, want %s", testCase.code)
			}
			if got := failureCode(t, err); got != testCase.code {
				t.Fatalf("Resolve() code = %q, want %q", got, testCase.code)
			}
			if kind := mustKind(t, err); kind != failure.BusinessRejection {
				t.Fatalf("failure kind = %q, want %q: a declaration error is a refusal, not a technical failure", kind, failure.BusinessRejection)
			}
		})
	}
}

func TestResolveRefusesDeclarationsThatCannotBeAttributed(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(*Contribution)
		code     string
		twoEntry bool
	}{
		{
			name:   "no ID",
			mutate: func(c *Contribution) { c.ID = "" },
			code:   "CONCERN_ID_REQUIRED",
		},
		{
			name:     "duplicate ID",
			mutate:   func(c *Contribution) { c.ID = "same" },
			code:     "CONCERN_ID_DUPLICATE",
			twoEntry: true,
		},
		{
			name:   "no contract version",
			mutate: func(c *Contribution) { c.Contract = "" },
			code:   "CONCERN_CONTRACT_REQUIRED",
		},
		{
			name:   "no handler",
			mutate: func(c *Contribution) { c.Handler = nil },
			code:   "CONCERN_HANDLER_REQUIRED",
		},
		{
			name:   "negative order",
			mutate: func(c *Contribution) { c.Order = -1 },
			code:   "CONCERN_ORDER_INVALID",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			first := contribution("c1", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, passingHandler())
			second := contribution("c2", KindInspection, JoinBeforeEffect, RoleGuard, 1, true, passingHandler())
			testCase.mutate(&first)
			entries := []Contribution{first}
			if testCase.twoEntry {
				testCase.mutate(&second)
				entries = append(entries, second)
			}
			_, err := Resolve(entries)
			if err == nil {
				t.Fatalf("Resolve() accepted an unattributable contribution, want %s", testCase.code)
			}
			if got := failureCode(t, err); got != testCase.code {
				t.Fatalf("Resolve() code = %q, want %q", got, testCase.code)
			}
		})
	}
}

func TestResolveRefusesAmbiguousOrderInsideOneJoinPoint(t *testing.T) {
	first := contribution("first", KindInspection, JoinBeforeEffect, RoleGuard, 5, true, passingHandler())
	second := contribution("second", KindAuthorization, JoinBeforeEffect, RoleGuard, 5, true, passingHandler())
	_, err := Resolve([]Contribution{first, second})
	if err == nil {
		t.Fatal("Resolve() accepted two contributions with one declared order")
	}
	if got := failureCode(t, err); got != "CONCERN_ORDER_AMBIGUOUS" {
		t.Fatalf("Resolve() code = %q, want CONCERN_ORDER_AMBIGUOUS", got)
	}
}

func TestResolveRefusesASecondTransactionBoundary(t *testing.T) {
	first := contribution("tx1", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler())
	second := contribution("tx2", KindTransaction, JoinTransaction, RoleBoundary, 1, true, passingHandler())
	_, err := Resolve([]Contribution{first, second})
	if err == nil {
		t.Fatal("Resolve() accepted two transaction boundaries")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_DUPLICATE" {
		t.Fatalf("Resolve() code = %q, want CONCERN_TRANSACTION_DUPLICATE", got)
	}
}

func TestResolveOrdersByIdDeclaredOrderNotDeclarationOrder(t *testing.T) {
	after := contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler())
	before := contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, passingHandler())
	policy := contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 1, true, passingHandler())
	audit := contribution("audit", KindAudit, JoinAfterEffect, RoleObserver, 1, true, passingHandler())
	plan := mustResolve(t, after, audit, policy, before)
	got := make([]string, 0, 4)
	for _, contribution := range plan.Contributions() {
		got = append(got, contribution.ID)
	}
	want := []string{"inspection", "authorization", "metrics", "audit"}
	if len(got) != len(want) {
		t.Fatalf("resolved %d contributions, want %d", len(got), len(want))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("resolved order = %v, want %v", got, want)
		}
	}
}

func TestResolveAcceptsTheSixConcernsAndOneEmptyPlan(t *testing.T) {
	plan, err := Resolve(nil)
	if err != nil {
		t.Fatalf("Resolve(nil) error = %v", err)
	}
	if !plan.Empty() {
		t.Fatal("Resolve(nil) returned a non-empty plan")
	}
	full := mustResolve(t,
		contribution("authentication", KindAuthentication, JoinBeforeEffect, RoleGuard, 0, true, passingHandler()),
		contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 1, true, passingHandler()),
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 2, true, passingHandler()),
		contribution("audit", KindAudit, JoinBeforeEffect, RoleGuard, 3, true, passingHandler()),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, passingHandler()),
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 1, false, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 2, false, passingHandler()),
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
	)
	if full.Empty() {
		t.Fatal("a plan with eight contributions reported empty")
	}
	if !full.RequiresUnitOfWork() {
		t.Fatal("a plan declaring a transaction did not require a unit of work")
	}
	noTransaction := mustResolve(t, contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()))
	if noTransaction.RequiresUnitOfWork() {
		t.Fatal("a plan declaring no transaction required a unit of work")
	}
	if len(AllKinds()) != 7 || len(AllJoinPoints()) != 3 || len(AllRoles()) != 3 {
		t.Fatal("a vocabulary list lost an entry")
	}
	for _, kind := range AllKinds() {
		if !kind.Known() {
			t.Fatalf("%q is listed by AllKinds but not Known", kind)
		}
	}
	for _, join := range AllJoinPoints() {
		if !join.Known() {
			t.Fatalf("%q is listed by AllJoinPoints but not Known", join)
		}
	}
	for _, role := range AllRoles() {
		if !role.Known() {
			t.Fatalf("%q is listed by AllRoles but not Known", role)
		}
	}
	if JoinBeforeEffect.Rank() >= JoinTransaction.Rank() || JoinTransaction.Rank() >= JoinAfterEffect.Rank() {
		t.Fatal("join point ranks are not the declared applied order")
	}
}

// mustKind returns the shared failure kind of err, failing the test when err
// does not implement the contract.
func mustKind(t *testing.T, err error) failure.Kind {
	t.Helper()
	f, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v does not implement failure.Failure", err)
	}
	return f.Kind()
}

// errProbe is an unclassified error used to check that the chain does not turn
// an unknown failure into a clean business rejection.
func errProbe() error { return errors.New("probe") }
