// Package commandwrap applies a concern.Engine to existing command boundaries
// without changing them.
//
// The wrapped executors and unit-of-work providers are not modified: this
// package supplies an adapter object, and the existing caller keeps its
// composition (authorizer, period state, recorder, persistence observer). That
// is what "transparent" means here — a concern plan is added around an existing
// boundary, not a new command path with its own authority.
//
// Two compositions are supported, and they differ in where the transaction
// boundary sits:
//
//   - Executor wraps an existing command.Executor, inside the existing
//     command.Invoker. The transaction concern opens after the invoker's own
//     input, authorization and period checks, which is the order the command
//     boundary already documents. Use this composition when the transaction
//     belongs to the concern plan.
//   - WrapInvoker wraps the whole command boundary. Guards run before the
//     invoker's authorizer. The invoker keeps its own transaction provider; a
//     plan that also declares one is refused as a conflict, because two
//     transaction boundaries around one operation would commit twice.
//
// This package owns no authority. It maps the command boundary's reports into
// concern records; it does not decide whether a command may run.
package commandwrap

import (
	"context"
	"fmt"
	"reflect"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/failure"
)

// isNilInterfaceValue reports whether a value stored in an interface is a typed
// nil: a non-nil interface whose dynamic value is nil. Calling a method on it
// panics, so the adapter refuses it as "not wrapped" instead.
func isNilInterfaceValue(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
		return reflected.IsNil()
	default:
		return false
	}
}

// ensureRecordChannel refuses a plan that declares a required record when no
// sink is configured.
//
// The command composition returns command.Result; the concern records travel
// between the chain and its caller and nowhere else. A sink is the only channel
// for a required record, so without one the evidence would be dropped even
// though the chain reported it. hookwrap applies the same rule for the hook
// contract.
func ensureRecordChannel(engine concern.Engine) error {
	if engine.Plan.HasRequiredRecords() && (engine.Sink == nil || isNilInterfaceValue(engine.Sink)) {
		return newAdapterError(
			"CONCERN_RECORD_SINK_UNAVAILABLE",
			"the plan declares a required record but no sink is configured; the command composition has no channel that keeps the required record, so it would be dropped",
		)
	}
	return nil
}

// Executor applies a resolved concern plan around an existing command.Executor.
//
// Next runs at most once per Execute: the engine calls the protected operation
// once, and a contribution never receives the executor.
type Executor struct {
	// Next is the existing executor implementation.
	Next command.Executor
	// Engine is the resolved concern plan and its sinks.
	Engine concern.Engine
	// Operation overrides the operation name recorded for this boundary.
	Operation string
	// Attempt is the caller's attempt number, copied into the records.
	Attempt int
}

// Execute runs the concern plan around Next.
//
// The result is Next's own result. A guard failure returns no result (the
// operation never ran). A required observer failure returns Next's result with
// the failure, because the effect may already be committed and hiding it would
// invite a caller to resend.
func (e Executor) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	if e.Next == nil || isNilInterfaceValue(e.Next) {
		return command.Result{}, &command.ExecutionError{
			Code:    "COMMAND_EXECUTOR_UNAVAILABLE",
			Message: "no executor is wrapped by the concern adapter",
		}
	}
	if err := ensureRecordChannel(e.Engine); err != nil {
		return command.Result{}, err
	}
	operation := concern.Operation{
		Name:    operationName(request, e.Operation),
		Attempt: e.Attempt,
		Reads:   snapshotInputs(request.Inputs),
	}
	var executed command.Result
	_, err := e.Engine.Run(ctx, operation, func(ctx context.Context) (concern.Outcome, error) {
		result, executeErr := e.Next.Execute(ctx, request)
		if executeErr != nil {
			return concern.Outcome{}, executeErr
		}
		executed = result
		return concern.Outcome{EffectApplied: effectReported(result)}, nil
	})
	if err != nil {
		return executed, err
	}
	return executed, nil
}

// operationName is the identity a record carries when the caller did not
// override it.
func operationName(request command.Request, override string) string {
	if override != "" {
		return override
	}
	return fmt.Sprintf("%s/%s#%s", request.Application, request.Pattern, request.Capability)
}

// effectReported projects the executor's own report. It is a report, not proof:
// the concern record copies it and never upgrades it to an observation.
func effectReported(result command.Result) bool {
	return result.Effect != nil || len(result.Applied) > 0
}

// snapshotInputs copies the declared inputs so a contribution cannot change what
// the next contribution, or the executor, sees.
func snapshotInputs(inputs map[string]string) map[string]string {
	if len(inputs) == 0 {
		return nil
	}
	copied := make(map[string]string, len(inputs))
	for name, value := range inputs {
		copied[name] = value
	}
	return copied
}

// UnitOfWork adapts an existing command.UnitOfWork for the concern engine.
//
// The engine's transaction contribution exists only when the plan declares one;
// this adapter does not begin anything by itself.
type UnitOfWork struct {
	// Next is the existing transaction provider.
	Next command.UnitOfWork
}

// Begin opens the wrapped provider transaction.
func (u UnitOfWork) Begin(ctx context.Context) (concern.Transaction, error) {
	if u.Next == nil || isNilInterfaceValue(u.Next) {
		return nil, fmt.Errorf("no unit of work is wrapped by the concern adapter")
	}
	transaction, err := u.Next.Begin(ctx)
	if err != nil {
		return nil, err
	}
	// The engine checks that Begin returned a transaction, but the wrapper is a
	// value type: a nil (or typed nil) transaction hidden in a non-nil wrapper
	// would slip past that check and panic at Commit after the effect ran. The
	// wrapper must therefore keep the nil fact visible by refusing it here.
	if transaction == nil || isNilInterfaceValue(transaction) {
		return nil, fmt.Errorf("the wrapped unit of work returned no transaction; the declared boundary cannot be honoured")
	}
	return wrappedTransaction{next: transaction}, nil
}

type wrappedTransaction struct {
	next command.Transaction
}

func (t wrappedTransaction) Commit(ctx context.Context) error {
	if t.next == nil || isNilInterfaceValue(t.next) {
		return fmt.Errorf("the wrapped transaction is unavailable; the declared boundary cannot be honoured")
	}
	return t.next.Commit(ctx)
}

func (t wrappedTransaction) Rollback(ctx context.Context) error {
	if t.next == nil || isNilInterfaceValue(t.next) {
		return fmt.Errorf("the wrapped transaction is unavailable; the declared boundary cannot be honoured")
	}
	return t.next.Rollback(ctx)
}

// CommandInvoke is a composed command boundary a caller can keep calling.
type CommandInvoke func(ctx context.Context, request command.Request) (command.Result, error)

// WrapInvoker adds a concern plan around an already-composed command boundary.
//
// The inner invoker keeps its own authorizer, period state, recorder,
// persistence observer and durable-store claim. Guards run before its
// authorization decision; observers run after it returned.
//
// An authorization contribution is refused here. The wrapped command boundary
// already owns the authorization decision (command.Invoker refuses to run
// without an Authorizer), so a second authorization guard placed outside it
// would be a second authority making a second decision. Authentication, input
// inspection and observers are the concerns this composition can add.
//
// A plan that declares a transaction is refused here, in both cases:
//   - the inner invoker already has a transaction provider: two transaction
//     boundaries around one operation would commit twice;
//   - the inner invoker has none: the engine's transaction would wrap the whole
//     boundary, so Begin would run before the invoker's authorization decision.
//     An unauthorized caller could then take a database connection and locks
//     before being refused.
//
// Callers that need a concern transaction use the Executor composition, which
// opens the transaction inside the invoker's checks.
func WrapInvoker(inner command.Invoker, engine concern.Engine) (CommandInvoke, error) {
	if engine.Plan.Declares(concern.KindAuthorization) {
		return nil, newAdapterError(
			"CONCERN_AUTHORIZATION_CONFLICT",
			"the plan declares an authorization contribution and the wrapped command boundary already owns the authorization decision; a second authorization guard outside it would be a second authority. Add authentication, inspection or observers here, or place authorization in a boundary that has none",
		)
	}
	if engine.Plan.RequiresUnitOfWork() {
		return nil, newAdapterError(
			"CONCERN_TRANSACTION_CONFLICT",
			"the plan declares a transaction boundary and WrapInvoker cannot place it after the wrapped command boundary's authorization and period checks; use the Executor composition so the transaction opens inside those checks",
		)
	}
	if err := ensureRecordChannel(engine); err != nil {
		return nil, err
	}
	return func(ctx context.Context, request command.Request) (command.Result, error) {
		operation := concern.Operation{
			Name:  operationName(request, ""),
			Reads: snapshotInputs(request.Inputs),
		}
		var executed command.Result
		_, err := engine.Run(ctx, operation, func(ctx context.Context) (concern.Outcome, error) {
			result, invokeErr := inner.Invoke(ctx, request)
			if invokeErr != nil {
				return concern.Outcome{}, invokeErr
			}
			executed = result
			return concern.Outcome{EffectApplied: effectReported(result)}, nil
		})
		return executed, err
	}, nil
}

// Compose builds the Executor composition with the checks a manual composition
// would leave to the caller.
//
// The Executor composition puts the concern transaction inside the invoker's
// checks. If the wrapped invoker already owns a transaction provider, the plan's
// transaction would open a second one; that is refused here instead of left to
// the caller to notice. A plan that requires a transaction and has no engine
// unit of work is refused before the boundary runs, so the declaration is never
// left inert.
//
// A caller that composes command.Invoker{Executor: Executor{...}, UnitOfWork: ...}
// by hand bypasses both checks; this helper is the checked path.
func Compose(inner command.Invoker, engine concern.Engine) (CommandInvoke, error) {
	if engine.Plan.Declares(concern.KindAuthorization) {
		return nil, newAdapterError(
			"CONCERN_AUTHORIZATION_CONFLICT",
			"the plan declares an authorization contribution and the wrapped command boundary already owns the authorization decision; the Executor composition sits inside that decision, so a second authorization guard there would be a second authority",
		)
	}
	if engine.Plan.RequiresUnitOfWork() {
		if inner.UnitOfWork != nil {
			return nil, newAdapterError(
				"CONCERN_TRANSACTION_CONFLICT",
				"the plan declares a transaction boundary and the wrapped command boundary already owns one; two transaction boundaries around one operation would commit twice",
			)
		}
		if engine.UnitOfWork == nil {
			return nil, newAdapterError(
				"CONCERN_TRANSACTION_UNAVAILABLE",
				"the plan declares a transaction boundary but no engine unit of work is configured",
			)
		}
	}
	if err := ensureRecordChannel(engine); err != nil {
		return nil, err
	}
	inner.Executor = Executor{Next: inner.Executor, Engine: engine}
	return inner.Invoke, nil
}

// adapterError is a refusal this adapter makes before running anything. It
// implements the shared failure contract so a caller branches on it the same way
// it branches on a concern chain failure.
type adapterError struct {
	code    string
	message string
}

func newAdapterError(code, message string) *adapterError {
	return &adapterError{code: code, message: message}
}

func (e *adapterError) Error() string { return e.code + ": " + e.message }

// FailureCode returns the machine-readable failure code.
func (e *adapterError) FailureCode() string { return e.code }

// FailureMessage returns the human-readable failure message.
func (e *adapterError) FailureMessage() string { return e.message }

// FailureCause returns the underlying error, which is always nil here.
func (e *adapterError) FailureCause() error { return nil }

// Kind classifies the failure. A composition conflict is a caller-side design
// error, so it is a clean business rejection rather than a technical failure.
func (e *adapterError) Kind() failure.Kind { return failure.BusinessRejection }

// Retryable reports whether the caller may resend. A composition conflict is
// permanent until the composition changes.
func (e *adapterError) Retryable() failure.RetryPolicy { return failure.NotRetryable }

// HasEffectUnknown reports whether the failure may have left an effect applied.
// This adapter refuses before running anything, so it is false.
func (e *adapterError) HasEffectUnknown() bool { return false }

var _ failure.Failure = (*adapterError)(nil)
