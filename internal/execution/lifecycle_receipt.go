package execution

import (
	"strconv"

	"tei/internal/command"
	"tei/internal/core"
)

// LifecycleReceipt is the receipt store a plan run writes and a later lookup
// reads. The same store serves both, and the key mapping comes from the caller
// through CommandIDFor, the seam the resolver already uses, so a writer and a
// reader cannot disagree about what one operation's command identity is.
//
// A plan attempt is one pass over the plan, so a step's receipt is keyed by the
// run, the operation and the attempt number (see ReceiptKeys). That keying is
// deliberate: command.Lifecycle refuses to dispatch a command that is already
// observed or unknown, which is the right rule for one external dispatch. A
// plan attempt that ends in a clean rejection may legitimately be retried by
// the next attempt, and the next attempt is a different command under this
// keying, so the lifecycle's refusal never contradicts the plan's resume rules.
// The previous attempt's record stays exactly where a lookup needs it.
type LifecycleReceipt struct {
	// Store is the durable lifecycle to write to.
	Store command.StageLifecycle
	// CommandID maps an operation to its receipt key for this attempt.
	CommandID CommandIDFor
	// Owner names who ran the attempt; the lifecycle refuses an empty owner.
	Owner string
	// Generation is the run attempt number. It is recorded as the attempt
	// number, not used as a takeover argument, because an attempt is not a
	// takeover.
	Generation int
}

// Configured reports whether a receipt store was supplied at all. A zero value
// writes nothing, which is "no receipt was attempted", not "the attempt was
// recorded".
func (r LifecycleReceipt) Configured() bool {
	return r.Store != nil && r.CommandID != nil && r.Owner != "" && r.Generation > 0
}

// ReceiptKeys returns the mapping from an operation to its receipt key for one
// attempt of one run. The format is fixed here, in one place, so that a
// writer and a reader built from two different attempts name the same
// operation the same way: run key, operation, attempt.
//
// An attempt is a number the caller passes rather than derives, so
// "the previous attempt" is a caller's statement and not a guess about
// protocol. A lookup asks for attempt-1; a writer uses attempt.
func ReceiptKeys(runKey string, attempt int) CommandIDFor {
	return func(operation core.CanonicalID) string {
		return runKey + "|" + string(operation) + "#" + strconv.Itoa(attempt)
	}
}
