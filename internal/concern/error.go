package concern

import (
	"tei/internal/failure"
)

// Error is a failure of the cross-cutting chain. It implements the shared
// failure.Failure contract, so a caller branches on it exactly as it branches on
// a command boundary failure: the Kind, the retry policy and the effect-unknown
// marker are the same three axes.
//
// The unexported classification fields keep the constructor in control: a chain
// failure is never created without stating what it means.
type Error struct {
	// Code is the machine-readable reason.
	Code string
	// Message is the human-readable description. It never carries secrets.
	Message string
	// Cause is the underlying error, if any.
	Cause error
	// Records are the run's records when a required one could not be stored, so a
	// boundary that returns only an error does not lose them. They are not in the
	// error text.
	Records []Record

	kind          failure.Kind
	retry         failure.RetryPolicy
	effectUnknown bool
}

// newError builds a chain failure with an explicit classification.
func newError(code, message string, cause error, kind failure.Kind, retry failure.RetryPolicy, effectUnknown bool) *Error {
	return &Error{Code: code, Message: message, Cause: cause, kind: kind, retry: retry, effectUnknown: effectUnknown}
}

// Error satisfies the error interface. The cause is appended so a reader of the
// chain failure can still see what the contribution said; the message is kept
// ahead of it because the chain's reason is what a caller branches on.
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
//
// A contribution that reported a classified failure keeps its own Kind. A
// contribution that returned an unclassified error is a technical failure, never
// a clean business rejection: an error nobody classified is not evidence that
// the request was refused.
func (e *Error) Kind() failure.Kind { return e.kind }

// Retryable reports whether the caller may resend the same operation identity.
//
// A failure that may already have applied an effect is LookupFirst even when it
// was declared retryable: the caller has to find out what landed before deciding
// anything.
func (e *Error) Retryable() failure.RetryPolicy {
	if e.effectUnknown && e.retry == failure.Retryable {
		return failure.LookupFirst
	}
	return e.retry
}

// HasEffectUnknown reports whether the failure may have left an effect applied
// whose existence the chain could not establish.
func (e *Error) HasEffectUnknown() bool { return e.effectUnknown }

// Ensure Error implements the shared failure contract.
var _ failure.Failure = (*Error)(nil)

// guardFailure classifies a failed required guard.
//
// A classified contribution failure keeps its own classification: the chain is
// not a second classifier. A failure that may already have applied an effect
// keeps that marker, because a guard that failed after writing half a prepared
// audit record must not invite a blind resend.
func guardFailure(err error) error {
	if classified, ok := failure.AsFailure(err); ok {
		if classified.HasEffectUnknown() || classified.Retryable() == failure.LookupFirst {
			return newError(
				"CONCERN_EFFECT_UNKNOWN",
				"a required guard failed and its effect may already be applied",
				err, classified.Kind(), failure.LookupFirst, true,
			)
		}
		return newError("CONCERN_GUARD_REFUSED", "a required guard refused the operation", err, classified.Kind(), classified.Retryable(), false)
	}
	return newError(
		"CONCERN_HANDLER_ERROR",
		"a required guard returned an error that states no failure classification",
		err, failure.TechnicalFailure, failure.NotRetryable, false,
	)
}

// observerFailure classifies a failed required observer.
//
// The operation already committed. The effect is known to exist, so the failure
// does not claim the effect is unknown; it says the observation did not happen.
// The retry policy is LookupFirst because resending would duplicate the effect:
// the caller has to look up what landed and then record or deliver separately.
//
// The Kind is TechnicalFailure even when the observer reported a classified
// business rejection. A decision taken after the effect cannot refuse work that
// already committed, so carrying the reported Kind here would tell a caller the
// request was refused when it was not. Only the effect-unknown marker of a
// classified failure is preserved, because that one still changes what a caller
// must do next.
func observerFailure(err error) error {
	if classified, ok := failure.AsFailure(err); ok {
		if classified.HasEffectUnknown() {
			// The Kind stays technical: the operation committed, so a reported
			// business rejection cannot refuse it. Only the uncertainty and the
			// lookup-first policy are carried through.
			return newError(
				"CONCERN_EFFECT_UNKNOWN",
				"an observer failed and may itself have applied a partial effect; look the observation up before deciding anything",
				err, failure.TechnicalFailure, failure.LookupFirst, true,
			)
		}
		return newError(
			"CONCERN_OBSERVER_FAILED",
			"a required observer failed after the effect was committed; look up the observation before deciding anything, and do not resend the operation itself",
			err, failure.TechnicalFailure, failure.LookupFirst, false,
		)
	}
	return newError(
		"CONCERN_OBSERVER_FAILED",
		"a required observer returned an error that states no failure classification; look up the observation before deciding anything, and do not resend the operation itself",
		err, failure.TechnicalFailure, failure.LookupFirst, false,
	)
}

// observerUnresolvedFailure classifies an optional observer whose failure says
// the observation may itself have applied a partial effect. It is not a warning:
// continuing would let the same delivery be attempted again as if nothing had
// been sent, so the chain stops and the caller looks the observation up first.
func observerUnresolvedFailure(err error) error {
	if _, ok := failure.AsFailure(err); ok {
		return newError(
			"CONCERN_OBSERVER_UNRESOLVED",
			"an optional observer failed and its effect may already be applied; look the observation up before attempting it again",
			err, failure.TechnicalFailure, failure.LookupFirst, true,
		)
	}
	return newError(
		"CONCERN_OBSERVER_UNRESOLVED",
		"an optional observer returned an error that states no failure classification; its effect is unknown",
		err, failure.TechnicalFailure, failure.LookupFirst, true,
	)
}
