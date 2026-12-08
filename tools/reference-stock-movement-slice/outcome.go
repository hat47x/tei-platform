package main

import "fmt"

// This slice reports an outcome on three axes, for the reason the reference
// order-confirm slice gives: one status field collapses "the business said no",
// "the system could not", and "we do not know yet" into the same word.
//
//	input      was the request accepted before anything ran?
//	execution  did the write run to a known end?
//	business   what did the business decide?
//
// The slice is small, so the axes are plain constants rather than a package
// that other code imports.

type inputState string

const (
	inputAccepted inputState = "accepted"
	inputRefused  inputState = "refused"
)

type executionState string

const (
	executionNotStarted       executionState = "not-started"
	executionCompleted        executionState = "completed"
	executionTechnicalFailure executionState = "technical-failure"
	executionUnknown          executionState = "unknown"
)

type businessState string

const (
	businessRecorded     businessState = "recorded"
	businessRefused      businessState = "refused"
	businessNotAttempted businessState = "not-attempted"
	businessNotRecorded  businessState = "not-recorded"
	businessUndetermined businessState = "undetermined"
)

// outcome is the three axes plus the facts a caller needs to act.
type outcome struct {
	Input           inputState     `json:"input"`
	Execution       executionState `json:"execution"`
	Business        businessState  `json:"business"`
	MovementID      int64          `json:"movementId,omitempty"`
	ResourceVersion uint64         `json:"resourceVersion,omitempty"`
	Replayed        bool           `json:"replayed,omitempty"`
	Message         string         `json:"message,omitempty"`
}

func (o outcome) String() string {
	return fmt.Sprintf("input=%s execution=%s business=%s movement=%d version=%d replayed=%v %s",
		o.Input, o.Execution, o.Business, o.MovementID, o.ResourceVersion, o.Replayed, o.Message)
}

// valid refuses a combination of the axes that cannot happen. A result that
// fails this check is a defect of the code that built it.
func (o outcome) valid() error {
	switch o.Input {
	case inputRefused:
		if o.Execution != executionNotStarted || o.Business != businessNotAttempted {
			return fmt.Errorf("a refused input must not start execution or a business decision")
		}
		return nil
	case inputAccepted:
	default:
		return fmt.Errorf("unknown input state %q", o.Input)
	}
	switch o.Execution {
	case executionNotStarted:
		return fmt.Errorf("an accepted input must start execution")
	case executionCompleted:
		switch o.Business {
		case businessRecorded, businessRefused, businessNotRecorded, businessUndetermined:
			return nil
		}
		return fmt.Errorf("a completed execution must carry a business decision, got %q", o.Business)
	case executionTechnicalFailure:
		if o.Business != businessNotAttempted {
			return fmt.Errorf("a technical failure before commit has no business decision, got %q", o.Business)
		}
		return nil
	case executionUnknown:
		if o.Business != businessUndetermined {
			return fmt.Errorf("an unknown execution has an undetermined business outcome, got %q", o.Business)
		}
		return nil
	}
	return fmt.Errorf("unknown execution state %q", o.Execution)
}
