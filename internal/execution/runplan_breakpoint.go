package execution

import (
	"context"

	"tei/internal/core"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// RunPlanWithBreakpoints runs the plan with the design's D0 "pause here"
// specification: the run stops before an operation a breakpoint names, and the
// record keeps the steps that ran, so resuming the same run key continues
// after the stop.
//
// The stop rides the existing unattended stop hook (PreconditionFunc): the run
// stops where it was told to, the record's status says "blocked", and the
// stopped step's detail names the breakpoint. A run with no breakpoints runs
// to the end, which is the behaviour every existing caller already has.
//
// Preconditions the caller already supplies are kept: a breakpoint that stops
// the run and a precondition that stops the run are both stops, and the one
// the caller wrote keeps its own reason.
func RunPlanWithBreakpoints(ctx context.Context, plan semantic.RunPlan, keyValues []string, journal Journal, step StepFunc, preconditions PreconditionFunc, resolve StepResolver, binding runlog.Binding, breakpoints Breakpoints) (runlog.Decision, []StepResult, error) {
	combined := combineStops(preconditions, breakpointPreconditions(breakpoints))
	return RunPlanBound(ctx, plan, keyValues, journal, step, combined, resolve, binding)
}

// combineStops answers one PreconditionFunc that asks both hooks in order: the
// caller's first, the breakpoints second. The first reason to answer wins, so
// a caller's own refusal is not relabelled as a breakpoint.
func combineStops(caller, breakpoints PreconditionFunc) PreconditionFunc {
	switch {
	case caller == nil && breakpoints == nil:
		return nil
	case caller == nil:
		return breakpoints
	case breakpoints == nil:
		return caller
	}
	return func(operation core.CanonicalID) string {
		if reason := caller(operation); reason != "" {
			return reason
		}
		return breakpoints(operation)
	}
}
