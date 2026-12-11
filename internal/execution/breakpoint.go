package execution

import (
	"tei/internal/core"
)

// Breakpoints are the "pause here" specification for a run plan: the design's
// D0 equivalent of a debugger's breakpoints, stated as the operations the run
// must stop before, rather than line numbers.
//
// A stop is a fact about the attempt, not an error. The record keeps the steps
// that ran, so resuming the same run key continues after the stop, and the
// record's status says "blocked" — the run answered what it could and stopped
// where it was told to. Nothing about the stop is hidden: the step result
// names the breakpoint it stopped on.
//
// The zero value is nil: a run without breakpoints runs to the end, which is
// the behaviour every existing caller already has.
type Breakpoints []core.CanonicalID

// StopsBefore reports whether the run must stop before this operation.
func (b Breakpoints) StopsBefore(operation core.CanonicalID) bool {
	for _, stop := range b {
		if stop == operation {
			return true
		}
	}
	return false
}

// reasonBreakpoint is the detail a stopped step carries. It names the stop as
// the stop, so a reader of the record cannot confuse "the run was told to stop
// here" with "the operation refused" — the two look the same in the status
// vocabulary, and only the detail tells them apart.
const reasonBreakpoint = "the run stops before this operation: a breakpoint names it"

// breakpointPreconditions adapts the breakpoints to the unattended stop hook.
// An unattended run already stops on an unmet precondition, so a breakpoint
// rides that hook there, and the caller's own reasons keep answering first.
func breakpointPreconditions(breakpoints Breakpoints) PreconditionFunc {
	if len(breakpoints) == 0 {
		return nil
	}
	return func(operation core.CanonicalID) string {
		if breakpoints.StopsBefore(operation) {
			return reasonBreakpoint
		}
		return ""
	}
}

// breakpointStops answers the reason when a breakpoint names the operation and
// the caller's own hook does not already stop it. The preconditions argument
// is the combined hook RunPlanBound received, so a caller's own refusal is not
// relabelled as a breakpoint.
func breakpointStops(operation core.CanonicalID, combined PreconditionFunc) string {
	if combined == nil {
		return ""
	}
	if reason := combined(operation); reason == reasonBreakpoint {
		return reason
	}
	return ""
}
