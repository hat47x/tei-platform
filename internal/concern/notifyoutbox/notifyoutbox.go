// Package notifyoutbox queues notification intents for a dispatcher that is not
// part of this package.
//
// It exists because "the notification was sent" and "the operation committed"
// are separate facts. A concern handler cannot prove delivery: a message that
// left this process was not necessarily received, and a receiver's
// acknowledgement is not the business consequence. So this handler records an
// intent and reports DeliveryNotAttempted — "queued, not sent" — and leaves the
// delivery state to a dispatcher and its receipt.
//
// The queue is a JSON Lines file written with internal/jsonl, the same append and
// read rules the other journals use. No dispatcher, retry loop, broker client or
// second delivery state is implemented here. A queued line is evidence that the
// intent was written, never that anyone was notified.
package notifyoutbox

import (
	"context"
	"encoding/json"
	"time"

	"tei/internal/concern"
	"tei/internal/failure"
	"tei/internal/jsonl"
)

// journalLabel names the file family in read and append errors.
const journalLabel = "notification outbox"

// Intent is one queued notification.
//
// Message carries only what the caller put there. The default message is the
// operation identity, which never contains the declared input values; a caller
// that needs a business payload composes it without copying credentials.
type Intent struct {
	// Operation is the operation identity the intent is about.
	Operation string `json:"operation"`
	// Contribution is the plan contribution that queued the intent.
	Contribution string `json:"contribution"`
	// Message is the notification text.
	Message string `json:"message"`
	// RequestedAt is when the intent was written, in RFC 3339 UTC.
	RequestedAt string `json:"requestedAt"`
	// Delivery is the delivery state at queue time. A queued intent has not
	// been attempted, so this is DeliveryNotAttempted and never "sent".
	Delivery string `json:"delivery"`
}

// Queue appends intents to one JSON Lines file.
type Queue struct {
	// Path is the outbox file. Its directory is created when needed.
	Path string
	// Now is the clock for RequestedAt. A nil clock uses time.Now; tests inject
	// one so the recorded time is deterministic.
	Now func() time.Time
	// Message builds the notification text from the operation identity. A nil
	// function uses the operation name.
	Message func(operation concern.Operation) string
}

// Handler returns a concern handler that queues one intent per run.
//
// The handler is meant for the after-effect join: it queues after the effect
// committed. Queuing before the effect would tell a dispatcher about work that
// may never happen.
func (q Queue) Handler(contributionID string) concern.Handler {
	return handler{queue: q, contribution: contributionID}
}

type handler struct {
	queue        Queue
	contribution string
}

// Handle implements concern.Handler.
func (h handler) Handle(ctx context.Context, operation concern.Operation) (concern.Observation, error) {
	at := time.Now().UTC()
	if h.queue.Now != nil {
		at = h.queue.Now().UTC()
	}
	message := operation.Name
	if h.queue.Message != nil {
		message = h.queue.Message(operation)
	}
	intent := Intent{
		Operation:    operation.Name,
		Contribution: h.contribution,
		Message:      message,
		RequestedAt:  at.Format(time.RFC3339),
		Delivery:     concern.DeliveryNotAttempted,
	}
	if err := jsonl.Append(h.queue.Path, journalLabel, intent); err != nil {
		// The append may have written a partial line before failing. Reporting
		// "not attempted" and an unknown effect keeps an optional notification
		// from being warned through: a re-queue without looking at the file can
		// duplicate the intent.
		return concern.Observation{Code: "queue-failed", Delivery: concern.DeliveryNotAttempted}, newError(
			"CONCERN_OUTBOX_APPEND_FAILED",
			"the notification intent could not be written to the outbox; look at the outbox before queueing it again",
			err,
		)
	}
	return concern.Observation{Code: "queued", Delivery: concern.DeliveryNotAttempted}, nil
}

// Read returns every queued intent.
//
// A missing file reads as empty. A damaged line is an error and the intents
// before it are returned.
func Read(path string) ([]Intent, error) {
	return jsonl.Read(path, journalLabel, func(line []byte) (Intent, error) {
		var intent Intent
		if err := json.Unmarshal(line, &intent); err != nil {
			return Intent{}, err
		}
		return intent, nil
	})
}

// Error is the handler's classified failure implementing the shared failure
// contract, so the concern chain does not need a second classifier.
type Error struct {
	Code    string
	Message string
	Cause   error
}

func newError(code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Cause: cause}
}

// Error satisfies the error interface.
func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Code + ": " + e.Message + " (" + e.Cause.Error() + ")"
	}
	return e.Code + ": " + e.Message
}

// Unwrap exposes the cause.
func (e *Error) Unwrap() error { return e.Cause }

// FailureCode returns the machine-readable code.
func (e *Error) FailureCode() string { return e.Code }

// FailureMessage returns the human-readable message.
func (e *Error) FailureMessage() string { return e.Message }

// FailureCause returns the underlying error.
func (e *Error) FailureCause() error { return e.Cause }

// Kind classifies the failure. A queue write failure is a technical failure:
// nothing about the business request was refused.
func (e *Error) Kind() failure.Kind { return failure.TechnicalFailure }

// Retryable reports whether the same operation identity may be resent. An
// outbox write may have appended a partial line, so the caller has to look at
// the outbox before queueing again: lookup-first, not a blind retry.
func (e *Error) Retryable() failure.RetryPolicy { return failure.LookupFirst }

// HasEffectUnknown reports that the queue write may have left a partial intent.
// This is why an optional notification stops instead of being warned through.
func (e *Error) HasEffectUnknown() bool { return true }

var _ failure.Failure = (*Error)(nil)
