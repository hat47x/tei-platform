package main

import (
	"strings"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// runPlanLookupKeyFor names the identity an earlier attempt sent under, for the
// external lookup.
//
// The template may name three things:
//
//   - `{operation}`: the capability the step runs.
//   - `{runKey}`: the run key (plan id and business key values).
//   - `{attempt}`: the attempt that actually sent the step, read from the run
//     record. It is not the current attempt and not "the previous attempt":
//     an attempt may only look and stop, and asking it would ask the wrong
//     identity.
//
// A template using `{attempt}` with a record that cannot name the sender
// produces no key, and the resolver reports that it has no identity to ask
// about instead of asking a guess. A caller that pins the attempt as a literal
// (for example `attempt-1/...`) is making its own statement about the sender,
// which this function does not rewrite.
func runPlanLookupKeyFor(inputs runPlanInputs, plan semantic.RunPlan, world ir.World, keyValues []string, journal execution.Journal) execution.ExternalLookupKeyFor {
	template := strings.TrimSpace(inputs.LookupKeyTemplate)
	if template == "" {
		template = "{operation}"
	}
	runKey := ""
	sender := sendingAttemptReader(plan, keyValues, journal)
	return func(operation core.CanonicalID) string {
		if !runPlanOperationIsDelegated(world, operation) {
			return ""
		}
		key := strings.ReplaceAll(template, "{operation}", string(operation))
		if strings.Contains(template, "{runKey}") {
			if runKey == "" {
				runKey = runlog.RunKey(string(plan.ID), keyValues)
			}
			key = strings.ReplaceAll(key, "{runKey}", runKey)
		}
		if strings.Contains(template, "{attempt}") {
			attempt, ok := sender(operation)
			if !ok {
				// Without the sending attempt there is no identity to ask about.
				// An empty key is reported by the resolver as a named failure,
				// not as "not found".
				return ""
			}
			key = strings.ReplaceAll(key, "{attempt}", attemptNumber(attempt))
		}
		return key
	}
}

// sendingAttemptReader returns the attempt that sent one operation, from the
// last run record. A record written before the field existed cannot say which
// attempt sent, so it answers false and the caller must report the gap.
func sendingAttemptReader(plan semantic.RunPlan, keyValues []string, journal execution.Journal) func(core.CanonicalID) (int, bool) {
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	return func(operation core.CanonicalID) (int, bool) {
		if journal == nil {
			return 0, false
		}
		last, found, err := journal.Last(runKey)
		if err != nil || !found {
			return 0, false
		}
		if attempt := last.UnresolvedAttempts[string(operation)]; attempt > 0 {
			return attempt, true
		}
		return 0, false
	}
}

// attemptNumber formats a positive attempt number for the key template.
func attemptNumber(value int) string {
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
