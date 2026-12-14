package concern

import (
	"context"
	"errors"
	"testing"

	"tei/internal/failure"
)

// transactionPreconditionHandler counts how often the transaction contribution
// itself ran. The engine runs it as a boundary precondition, not as a provider
// call.
type preconditionHandler struct {
	calls int
	err   error
}

func (h *preconditionHandler) Handle(context.Context, Operation) (Observation, error) {
	h.calls++
	return Observation{Code: "boundary-ok"}, h.err
}

func TestOptionalGuardThatMayHaveAppliedAnEffectStillStopsTheOperation(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	guard := &testHandler{err: partialFailure()}
	plan := mustResolve(t, contribution("optional-check", KindInspection, JoinBeforeEffect, RoleGuard, 0, false, guard))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a stop: an optional contribution whose effect may have landed is not a warning")
	}
	if got := failureCode(t, err); got != "CONCERN_EFFECT_UNKNOWN" {
		t.Fatalf("failure code = %q, want CONCERN_EFFECT_UNKNOWN", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
	record := recordByID(t, result, "optional-check")
	if record.Status != StatusFailed {
		t.Fatalf("record status = %q, want %q", record.Status, StatusFailed)
	}
	if !record.EffectUnknown {
		t.Fatal("record EffectUnknown = false, want true")
	}
}

func TestTransactionUnavailableIsRefusedBeforeAnyGuardRuns(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{}
	plan := mustResolve(t,
		contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 0, true, guard),
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, &preconditionHandler{}),
	)
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a transaction-unavailable refusal")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_UNAVAILABLE", got)
	}
	if guard.calls != 0 {
		t.Fatalf("a guard ran %d times before the configuration gap was refused, want 0", guard.calls)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
}

func TestATransactionContributionRunsAsTheBoundaryPrecondition(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	precondition := &preconditionHandler{}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, precondition),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, &testHandler{}),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if precondition.calls != 1 {
		t.Fatalf("the transaction precondition ran %d times, want 1: a declaration whose check never runs is inert", precondition.calls)
	}
	if unit.begins != 1 || unit.commits != 1 {
		t.Fatalf("transaction begins=%d commits=%d, want 1/1", unit.begins, unit.commits)
	}
	record := recordByID(t, result, "transaction")
	if record.Status != StatusApplied {
		t.Fatalf("transaction record status = %q, want %q", record.Status, StatusApplied)
	}
	if record.Code != "boundary-ok" {
		t.Fatalf("transaction record code = %q, want boundary-ok", record.Code)
	}
}

func TestATransactionPreconditionFailureStopsBeforeTheProviderTransactionBegins(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{}
	precondition := &preconditionHandler{err: errors.New("isolation unsupported")}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, precondition))
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the boundary precondition failure")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure for an unclassified precondition error", got)
	}
	if unit.begins != 0 {
		t.Fatalf("transaction began %d times after a failed precondition, want 0", unit.begins)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
	if result.Transaction != TransactionBeginFailed {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionBeginFailed)
	}
	if record := recordByID(t, result, "transaction"); record.Status != StatusFailed {
		t.Fatalf("transaction record status = %q, want %q", record.Status, StatusFailed)
	}
}

func TestAGuardFailureKeepsItsEffectUnknownMarkerInTheRecord(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{err: partialFailure()}
	plan := mustResolve(t, contribution("prepared-audit", KindAudit, JoinBeforeEffect, RoleGuard, 0, true, guard))
	engine := Engine{Plan: plan}
	result, _ := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	record := recordByID(t, result, "prepared-audit")
	if !record.EffectUnknown {
		t.Fatal("record EffectUnknown = false, want true for a failure that may have applied an effect")
	}
	if record.Status != StatusFailed {
		t.Fatalf("record status = %q, want %q: an uncertain guard failure is not a clean refusal", record.Status, StatusFailed)
	}
}
