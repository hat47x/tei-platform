package main

import (
	"encoding/json"
	"fmt"
	"io"

	"tei/internal/failure"
)

// The result of one operation is a product of three axes, not one status.
//
//   - input: was the request (and the declaration it runs under) accepted
//     before anything ran?
//   - execution: did the operation run to a known end?
//   - business: what did the business rule decide?
//
// A single status field collapses these and loses information: a business
// rejection reported as "success with an error message", or "no data" that
// cannot be told apart from "could not read". The exit code and the stderr line
// are projections of this product for a shell; they lose detail on purpose, and
// the stdout JSON keeps all of it.
const resultSchema = "tei.reference.order-confirm-slice.result/v0"

// InputState is the input axis.
type InputState string

const (
	InputAccepted InputState = "accepted"
	InputRefused  InputState = "refused"
)

// ExecutionState is the execution axis.
type ExecutionState string

const (
	// ExecutionNotStarted: nothing ran, because the input was refused.
	ExecutionNotStarted ExecutionState = "not-started"
	// ExecutionCompleted: the operation reached a known end (confirmed or
	// rejected). A business rejection is a completed execution.
	ExecutionCompleted ExecutionState = "completed"
	// ExecutionTechnicalFailure: the operation failed before its commit and
	// the business transaction was rolled back.
	ExecutionTechnicalFailure ExecutionState = "technical-failure"
	// ExecutionUnknown: the commit was sent and its outcome is not known.
	ExecutionUnknown ExecutionState = "unknown"
)

// BusinessState is the business axis.
type BusinessState string

const (
	BusinessConfirmed    BusinessState = "confirmed"
	BusinessRejected     BusinessState = "rejected"
	BusinessNotAttempted BusinessState = "not-attempted"
	BusinessUndetermined BusinessState = "undetermined"
)

// InputAxis carries the refusal, if any.
type InputAxis struct {
	State   InputState `json:"state"`
	Code    string     `json:"code,omitempty"`
	Message string     `json:"message,omitempty"`
}

// ExecutionAxis carries how the operation ended and what a caller may do next.
type ExecutionAxis struct {
	State   ExecutionState      `json:"state"`
	Retry   failure.RetryPolicy `json:"retry,omitempty"`
	Code    string              `json:"code,omitempty"`
	Message string              `json:"message,omitempty"`
}

// BusinessAxis carries the business decision.
type BusinessAxis struct {
	State       BusinessState `json:"state"`
	Reason      string        `json:"reason,omitempty"`
	Message     string        `json:"message,omitempty"`
	OrderID     int64         `json:"orderId,omitempty"`
	OrderNumber string        `json:"orderNumber,omitempty"`
}

// NumberingView says which numbering rule ran and in which commit unit.
type NumberingView struct {
	Rule string `json:"rule"`
	Gaps string `json:"gaps"`
	// Reset is the declared restart.
	Reset string `json:"reset"`
	// CommitUnit is "same-as-business" for gaps: not-allowed and
	// "separate-short" for gaps: allowed. It is read from the declaration.
	CommitUnit string `json:"commitUnit"`
	// StoreKey is the counter row (rule and period) the number came from.
	StoreKey string `json:"storeKey,omitempty"`
}

// Result is the product of the three axes for one confirm operation.
type Result struct {
	Schema           string         `json:"schema"`
	Operation        string         `json:"operation"`
	Input            InputAxis      `json:"input"`
	Execution        ExecutionAxis  `json:"execution"`
	Business         BusinessAxis   `json:"business"`
	OperationContext *ContextView   `json:"operationContext,omitempty"`
	Numbering        *NumberingView `json:"numbering,omitempty"`
}

func newResult() Result {
	return Result{Schema: resultSchema, Operation: "sales.order.confirm"}
}

// inputRefused is a result for a request refused before anything ran.
func inputRefused(code, message string) Result {
	r := newResult()
	r.Input = InputAxis{State: InputRefused, Code: code, Message: message}
	r.Execution = ExecutionAxis{State: ExecutionNotStarted}
	r.Business = BusinessAxis{State: BusinessNotAttempted}
	return r
}

// Validate refuses combinations of the axes that cannot happen. A result that
// fails this check is a defect of the code that built it.
func (r Result) Validate() error {
	switch r.Input.State {
	case InputRefused:
		if r.Execution.State != ExecutionNotStarted || r.Business.State != BusinessNotAttempted {
			return fmt.Errorf("a refused input must not start execution or a business decision")
		}
		return nil
	case InputAccepted:
	default:
		return fmt.Errorf("unknown input state %q", r.Input.State)
	}
	switch r.Execution.State {
	case ExecutionCompleted:
		if r.Business.State != BusinessConfirmed && r.Business.State != BusinessRejected {
			return fmt.Errorf("a completed execution must carry a business decision, got %q", r.Business.State)
		}
		if r.Business.State == BusinessRejected && r.Business.Reason == "" {
			return fmt.Errorf("a business rejection must carry a reason code")
		}
	case ExecutionTechnicalFailure:
		if r.Business.State != BusinessNotAttempted {
			return fmt.Errorf("a technical failure before commit has no business decision, got %q", r.Business.State)
		}
		if r.Execution.Retry == "" {
			return fmt.Errorf("a technical failure must say whether it may be retried")
		}
	case ExecutionUnknown:
		if r.Business.State != BusinessUndetermined {
			return fmt.Errorf("an unknown execution has an undetermined business outcome, got %q", r.Business.State)
		}
		if r.Execution.Retry != failure.LookupFirst {
			return fmt.Errorf("an unknown execution must be looked up before a retry")
		}
	case ExecutionNotStarted:
		// An accepted request that never ran: a batch stopped before this
		// order's unit. It has no decision and must say why and whether it
		// may be sent again.
		if r.Business.State != BusinessNotAttempted {
			return fmt.Errorf("an execution that did not start has no business decision, got %q", r.Business.State)
		}
		if r.Execution.Code == "" || r.Execution.Retry == "" {
			return fmt.Errorf("an accepted request that did not start must say why and whether it may be retried")
		}
	default:
		return fmt.Errorf("unknown execution state %q", r.Execution.State)
	}
	return nil
}

// Exit codes of this generated-application CLI. They are this CLI's own public
// contract (#5821): they are not the TEI CLI's codes, and they deliberately do
// not encode the reason. A caller that needs the reason reads stdout.
const (
	ExitConfirmed        = 0
	ExitInputRefused     = 2
	ExitBusinessRejected = 3
	ExitTechnicalFailure = 4
	ExitOutcomeUnknown   = 5
)

// ExitCode projects the result onto the exit code. The projection is lossy:
// every business rejection reason maps to the same code.
func (r Result) ExitCode() int {
	switch {
	case r.Input.State == InputRefused:
		return ExitInputRefused
	case r.Execution.State == ExecutionUnknown:
		return ExitOutcomeUnknown
	case r.Execution.State == ExecutionTechnicalFailure, r.Execution.State == ExecutionNotStarted:
		return ExitTechnicalFailure
	case r.Business.State == BusinessRejected:
		return ExitBusinessRejected
	default:
		return ExitConfirmed
	}
}

// Diagnostic is the one human-readable line for stderr, or "" on success.
// It never goes to stdout, so stdout stays one machine-readable document.
func (r Result) Diagnostic() string {
	switch {
	case r.Input.State == InputRefused:
		return fmt.Sprintf("input refused: %s: %s", r.Input.Code, r.Input.Message)
	case r.Execution.State == ExecutionUnknown:
		return fmt.Sprintf("outcome unknown: %s: look the order up before retrying", r.Execution.Message)
	case r.Execution.State == ExecutionNotStarted:
		return fmt.Sprintf("not started (%s): %s", r.Execution.Retry, r.Execution.Message)
	case r.Execution.State == ExecutionTechnicalFailure:
		return fmt.Sprintf("technical failure (%s): %s", r.Execution.Retry, r.Execution.Message)
	case r.Business.State == BusinessRejected:
		return fmt.Sprintf("business rejection: %s: %s", r.Business.Reason, r.Business.Message)
	}
	return ""
}

// Emit writes the result: the full product as one JSON document on stdout and,
// when there is one, one diagnostic line on stderr. It returns the exit code.
func (r Result) Emit(stdout, stderr io.Writer) int {
	if err := r.Validate(); err != nil {
		// A result that breaks its own invariants is a defect; report it as an
		// unknown outcome so no caller reads it as success.
		fmt.Fprintf(stderr, "internal error: inconsistent result: %v\n", err)
		return ExitOutcomeUnknown
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(r); err != nil {
		fmt.Fprintf(stderr, "internal error: write result: %v\n", err)
		return ExitOutcomeUnknown
	}
	if line := r.Diagnostic(); line != "" {
		fmt.Fprintln(stderr, line)
	}
	return r.ExitCode()
}

// rejection is a business rejection raised by the confirm operation itself.
// It satisfies failure.Failure, so the numbering exhaustion and these
// rejections reach the business axis through one contract.
type rejection struct {
	code    string
	message string
}

func (e *rejection) Error() string                  { return e.code + ": " + e.message }
func (e *rejection) FailureCode() string            { return e.code }
func (e *rejection) FailureMessage() string         { return e.message }
func (e *rejection) FailureCause() error            { return nil }
func (e *rejection) Kind() failure.Kind             { return failure.BusinessRejection }
func (e *rejection) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (e *rejection) HasEffectUnknown() bool         { return false }
