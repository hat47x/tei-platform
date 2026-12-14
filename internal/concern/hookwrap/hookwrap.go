// Package hookwrap applies a concern.Engine around an existing hook
// implementation without changing the hook package or its runner.
//
// The wrapped implementation is the L4 body a declared hook phase runs. The
// concern plan adds guards before that body and observers after it, under the
// same existing hook.Runner that already resolves phases, scopes and declared
// calls. This package therefore adds no hook phase, no second runner and no
// authority: the hook declaration remains the owner of what a phase may do.
//
// The hook contract returns an error and no records, so this adapter requires a
// sink when the plan declares a required record: otherwise a required record
// would have nowhere to go and would be silently dropped.
package hookwrap

import (
	"context"
	"fmt"
	"reflect"

	"tei/internal/concern"
	"tei/internal/failure"
	"tei/internal/hook"
)

// Implementation wraps an existing hook.Implementation.
type Implementation struct {
	// Next is the existing hook body.
	Next hook.Implementation
	// Engine applies the resolved plan around Next.
	Engine concern.Engine
	// Operation overrides the operation identity written to the records. Nil
	// uses "application/pattern@phase".
	Operation func(hook.Invocation) concern.Operation
	// RefusalOutcome maps a clean guard refusal to one of the hook outcome
	// names the vocabulary declares (hook.NotSatisfiedOutcomes). Nil leaves a
	// refusal as the chain's own error.
	//
	// The body of the Hook remains the owner of the declared outcome vocabulary:
	// the adapter never invents a name, and the existing hook.Runner refuses one
	// that is not declared. A refusal that may already have applied an effect is
	// never mapped to a business outcome.
	RefusalOutcome func(failureCode string) (outcome string, mapped bool)
}

// configurationError is a refusal this adapter makes before running a hook. It
// implements the shared failure contract so a caller branches on it like any
// other chain failure.
type configurationError struct{ code, message string }

func newConfigurationError(code, message string) *configurationError {
	return &configurationError{code: code, message: message}
}

func (e *configurationError) Error() string                  { return e.code + ": " + e.message }
func (e *configurationError) FailureCode() string            { return e.code }
func (e *configurationError) FailureMessage() string         { return e.message }
func (e *configurationError) FailureCause() error            { return nil }
func (e *configurationError) Kind() failure.Kind             { return failure.BusinessRejection }
func (e *configurationError) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (e *configurationError) HasEffectUnknown() bool         { return false }

var _ failure.Failure = (*configurationError)(nil)

// isNilInterfaceValue reports whether an interface value holds a typed nil. A
// body assigned that way passes a plain nil check and panics when called.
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

// guardRefusedCode is the concern chain's code for a required guard's refusal.
// Only that code is a hook decision; other business rejections the chain
// produces are configuration gaps, not outcomes.
const guardRefusedCode = "CONCERN_GUARD_REFUSED"

// validate checks the boundaries New refuses. The run path calls it too: the
// exported Implementation struct can be built without New, and the checks must
// not be bypassable by a direct construction.
func validate(next hook.Implementation, engine concern.Engine) error {
	if next == nil || isNilInterfaceValue(next) {
		return newConfigurationError(
			"CONCERN_HOOK_IMPLEMENTATION_UNAVAILABLE",
			"no hook implementation is wrapped by the concern adapter",
		)
	}
	if engine.Plan.Declares(concern.KindAuthorization) {
		return newConfigurationError(
			"CONCERN_AUTHORIZATION_CONFLICT",
			"the plan declares an authorization contribution; a hook phase does not own the authorization decision, so a second authorization guard there would be a second authority",
		)
	}
	// A typed nil sink is not a channel: the engine treats it as no sink and
	// skips Emit, while the hook contract has no return channel of its own.
	if engine.Plan.HasRequiredRecords() && (engine.Sink == nil || isNilInterfaceValue(engine.Sink)) {
		return newConfigurationError(
			"CONCERN_RECORD_SINK_UNAVAILABLE",
			"the plan declares a required record but no usable sink is configured; a hook adapter has no return channel for records, so the required record would be dropped",
		)
	}
	return nil
}

// New builds the adapter. It refuses a nil hook body, and a plan with required
// records when no sink is configured: the hook contract has no return channel
// for records, so a required record would be dropped.
func New(next hook.Implementation, engine concern.Engine) (Implementation, error) {
	if err := validate(next, engine); err != nil {
		return Implementation{}, err
	}
	return Implementation{Next: next, Engine: engine}, nil
}

// Run applies the concern plan around the existing hook body.
func (i Implementation) Run(ctx context.Context, invocation hook.Invocation) error {
	_, err := i.run(ctx, invocation, func(ctx context.Context) error {
		return i.Next.Run(ctx, invocation)
	})
	return err
}

// RunWithCaller applies the concern plan around the existing hook body and
// preserves the calling boundary the hook.Runner derived from the declaration.
//
// The wrapped body is only given the caller if it is a CallingImplementation
// itself; the adapter never invents a caller and never calls RunWithCaller on a
// body that does not declare that contract.
func (i Implementation) RunWithCaller(ctx context.Context, invocation hook.Invocation, caller hook.Caller) error {
	if err := validate(i.Next, i.Engine); err != nil {
		return err
	}
	if calling, ok := i.Next.(hook.CallingImplementation); ok {
		_, err := i.run(ctx, invocation, func(ctx context.Context) error {
			return calling.RunWithCaller(ctx, invocation, caller)
		})
		return err
	}
	return i.Run(ctx, invocation)
}

// run executes the plan around the hook body.
func (i Implementation) run(ctx context.Context, invocation hook.Invocation, next func(context.Context) error) (concern.Result, error) {
	if err := validate(i.Next, i.Engine); err != nil {
		return concern.Result{}, err
	}
	operation := operationFor(invocation)
	if i.Operation != nil {
		operation = i.Operation(invocation)
	}
	result, err := i.Engine.Run(ctx, operation, func(engineContext context.Context) (concern.Outcome, error) {
		// A hook phase is not the command boundary: it returns no reported
		// effect, so EffectApplied stays false. That is "the hook did not
		// report one", not "the hook had no effect". The context the engine
		// passes is the one bound to the declared transaction; discarding it
		// would silently take the hook body off that transaction.
		return concern.Outcome{EffectApplied: false}, next(engineContext)
	})
	if err != nil {
		return result, i.refusalOutcome(err)
	}
	return result, nil
}

// refusalOutcome maps a clean guard refusal to the hook outcome vocabulary.
//
// Only a classified business rejection that is neither uncertain nor
// lookup-first may map: those two would otherwise be read as "the hook decided
// not to satisfy the condition" when the effect existence is unknown.
func (i Implementation) refusalOutcome(err error) error {
	if i.RefusalOutcome == nil {
		return err
	}
	classified, ok := failure.AsFailure(err)
	if !ok || classified.Kind() != failure.BusinessRejection {
		return err
	}
	if classified.FailureCode() != guardRefusedCode {
		return err
	}
	if classified.HasEffectUnknown() || classified.Retryable() == failure.LookupFirst {
		return err
	}
	outcome, mapped := i.RefusalOutcome(classified.FailureCode())
	if !mapped || outcome == "" {
		return err
	}
	return &hook.NotSatisfied{Outcome: outcome, Reason: classified.FailureMessage(), Cause: err}
}

// operationFor derives the record identity from the invocation.
func operationFor(invocation hook.Invocation) concern.Operation {
	reads := make(map[string]string, len(invocation.Reads))
	for attribute, value := range invocation.Reads {
		reads[string(attribute)] = value
	}
	return concern.Operation{
		Name:  fmt.Sprintf("%s/%s@%s", invocation.Application, invocation.Pattern, invocation.Phase),
		Reads: reads,
	}
}
