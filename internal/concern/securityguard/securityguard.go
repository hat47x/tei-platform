// Package securityguard turns existing TEI security capabilities into
// cross-cutting concern handlers.
//
// It delegates the decision to an existing capabilityinvoke adapter — the same
// adapter a Driver or Host uses for security.authenticate and
// security.authorize. The package does not evaluate credits, credentials,
// roles, organizations or policies itself, and it owns no trust store:
//
//   - authentication and authorization are decided by the supplied adapter;
//   - this package only says, in the concern vocabulary, what the adapter
//     answered and whether the answer counts as "may proceed";
//   - a denial is a business rejection, and an adapter that could not finish
//     its judgement is a technical failure — the existing distinction between
//     "refused" and "could not decide".
//
// A guard built here is a Guard in a concern plan, so it runs before an effect
// and its refusal stops the operation. It never runs after the effect.
package securityguard

import (
	"context"
	"fmt"
	"reflect"

	"tei/internal/concern"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/semantic/capabilityinvoke"
)

// Adapter is the existing capability invocation contract. A legacy or Host
// adapter satisfies it; this package does not define a second one.
type Adapter interface {
	Invoke(ctx context.Context, capability core.CanonicalID, input any) (capabilityinvoke.BusinessResult, error)
}

// Guard is a concern handler backed by an existing security capability
// adapter.
type Guard struct {
	// Adapter performs the decision.
	Adapter Adapter
	// Capability is the capability to invoke, for example security.authenticate.
	Capability core.CanonicalID
	// Input projects the operation snapshot into the adapter's input value.
	Input func(operation concern.Operation) (any, error)
	// AllowOutcome is the outcome name that means "may proceed", for example
	// "authenticated" or "allowed". Any other named outcome is a refusal.
	AllowOutcome core.LocalName
	// DeniedCode is the failure code reported for a refusal. Empty means
	// CONCERN_SECURITY_DENIED.
	DeniedCode string
	// DenialReason extracts the adapter's reason from its denial payload when
	// the payload is one this code identifies. An empty function leaves the
	// reason out of the message.
	DenialReason func(payload any) string
}

// isNilInterfaceValue reports whether an interface value holds a typed nil. A
// nil adapter behind an interface would pass a plain nil check and panic on
// Invoke, so the guard refuses it instead.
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

// Handle implements concern.Handler.
func (g Guard) Handle(ctx context.Context, operation concern.Operation) (concern.Observation, error) {
	if g.Adapter == nil || isNilInterfaceValue(g.Adapter) {
		return concern.Observation{}, newError(
			"CONCERN_SECURITY_ADAPTER_UNAVAILABLE",
			"no security capability adapter is configured; a guard without an adapter would decide nothing",
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		)
	}
	input := any(nil)
	if g.Input != nil {
		projected, err := g.Input(operation)
		if err != nil {
			return concern.Observation{}, newError(
				"CONCERN_SECURITY_INPUT_UNAVAILABLE",
				"the operation snapshot could not be projected into the security capability's input",
				err, failure.TechnicalFailure, failure.NotRetryable, false,
			)
		}
		input = projected
	}
	result, err := g.Adapter.Invoke(ctx, g.Capability, input)
	if err != nil {
		// The judgement itself did not complete. That is not a refusal. The
		// shared failure contract may still say the adapter's own work is
		// uncertain (a partial credential or evidence write); dropping that would
		// invite a resend the caller must not make, so the retry policy and the
		// effect-unknown marker are carried through. The Kind stays technical:
		// an incomplete judgement is not a business decision.
		// An unclassified adapter failure leaves the judgement in an unknown
		// state. Fail closed: carry effect-unknown and lookup-first so an
		// optional guard stops instead of warning through an undecided check.
		retry := failure.LookupFirst
		effectUnknown := true
		if classified, ok := failure.AsFailure(err); ok {
			retry = classified.Retryable()
			effectUnknown = classified.HasEffectUnknown() || classified.Retryable() == failure.LookupFirst
			if effectUnknown {
				retry = failure.LookupFirst
			}
		}
		return concern.Observation{}, newError(
			"CONCERN_SECURITY_DECISION_FAILED",
			"the security capability's decision could not be completed",
			err, failure.TechnicalFailure, retry, effectUnknown,
		)
	}
	if result.Capability != g.Capability {
		return concern.Observation{}, newError(
			"CONCERN_SECURITY_CAPABILITY_MISMATCH",
			fmt.Sprintf("the adapter returned a result for capability %s while %s was requested", result.Capability, g.Capability),
			nil, failure.TechnicalFailure, failure.NotRetryable, false,
		)
	}
	if result.Mode != capabilityinvoke.ResultOutcome {
		// A security decision is expressed as a named outcome. A single-output
		// result would leave this guard unable to tell refusal from acceptance.
		return concern.Observation{}, newError(
			"CONCERN_SECURITY_RESULT_MODE_UNEXPECTED",
			fmt.Sprintf("the security capability returned result mode %q; a named outcome is required to decide", result.Mode),
			nil, failure.TechnicalFailure, failure.NotRetryable, false,
		)
	}
	if result.Outcome == g.AllowOutcome {
		return concern.Observation{Code: string(result.Outcome)}, nil
	}
	code := g.DeniedCode
	if code == "" {
		code = "CONCERN_SECURITY_DENIED"
	}
	reason := ""
	if g.DenialReason != nil {
		reason = g.DenialReason(result.Payload)
	}
	message := fmt.Sprintf("the security capability answered %q", result.Outcome)
	if reason != "" {
		message += " (reason: " + reason + ")"
	}
	return concern.Observation{Code: string(result.Outcome)}, newError(code, message, nil, failure.BusinessRejection, failure.NotRetryable, false)
}

// Authentication builds a guard for an existing authentication capability.
// The adapter is the same implementation the boundary would use for
// security.authenticate.
func Authentication(adapter Adapter, capability core.CanonicalID, allow core.LocalName, input func(concern.Operation) (any, error)) Guard {
	return Guard{
		Adapter:      adapter,
		Capability:   capability,
		Input:        input,
		AllowOutcome: allow,
		DeniedCode:   "CONCERN_AUTHENTICATION_DENIED",
	}
}

// Authorization builds a guard for an existing authorization capability.
func Authorization(adapter Adapter, capability core.CanonicalID, allow core.LocalName, input func(concern.Operation) (any, error)) Guard {
	return Guard{
		Adapter:      adapter,
		Capability:   capability,
		Input:        input,
		AllowOutcome: allow,
		DeniedCode:   "CONCERN_AUTHORIZATION_DENIED",
	}
}

// Error is a guard failure implementing the shared failure contract.
type Error struct {
	Code    string
	Message string
	Cause   error

	kind          failure.Kind
	retry         failure.RetryPolicy
	effectUnknown bool
}

func newError(code, message string, cause error, kind failure.Kind, retry failure.RetryPolicy, effectUnknown bool) *Error {
	return &Error{Code: code, Message: message, Cause: cause, kind: kind, retry: retry, effectUnknown: effectUnknown}
}

// Error satisfies the error interface.
func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Code + ": " + e.Message + " (" + e.Cause.Error() + ")"
	}
	return e.Code + ": " + e.Message
}

// Unwrap exposes the cause to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }

// FailureCode returns the machine-readable failure code.
func (e *Error) FailureCode() string { return e.Code }

// FailureMessage returns the human-readable failure message.
func (e *Error) FailureMessage() string { return e.Message }

// FailureCause returns the underlying error, if any.
func (e *Error) FailureCause() error { return e.Cause }

// Kind classifies the business meaning of the failure.
func (e *Error) Kind() failure.Kind { return e.kind }

// Retryable reports whether the caller may resend the same operation identity.
func (e *Error) Retryable() failure.RetryPolicy { return e.retry }

// HasEffectUnknown reports whether the failure may have left an effect applied.
func (e *Error) HasEffectUnknown() bool { return e.effectUnknown }

var _ failure.Failure = (*Error)(nil)
