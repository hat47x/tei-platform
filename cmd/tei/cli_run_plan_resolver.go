package main

import (
	"fmt"
	"strings"

	"tei/internal/command"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// runPlanResolver builds the lifecycle half of the lookup: the answer to "did
// an earlier attempt's effect land?" for each unresolved step.
//
// The identity is the one the run writes receipts under: the run key, the
// operation and the attempt that actually sent. Asking under the operation name
// alone would never match a receipt, and asking the newest attempt would
// mistake a lookup-only attempt for the sender. Both of those mistakes release
// a step whose effect is still unknown.
//
// Without -lifecycle the answer is nil, and the preflight and the runner build
// the same resolver from the lifecycle store they were given; this command only
// needs its own when composing with an external lookup.
//
// A state file that cannot be read becomes a resolver that fails for every
// operation, so the cause is reported against the operation it affects instead
// of silently turning into "no lookup".
func runPlanResolver(inputs runPlanInputs, plan semantic.RunPlan, keyValues []string, journal execution.Journal) execution.StepResolver {
	path := strings.TrimSpace(inputs.LifecyclePath)
	if path == "" {
		return nil
	}
	store, err := command.OpenDurableLifecycle(path)
	if err != nil {
		return failingRunPlanLookup(fmt.Sprintf("-lifecycle %s: %v", path, err))
	}
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	var last runlog.Record
	found := false
	if journal != nil {
		record, ok, readErr := journal.Last(runKey)
		if readErr != nil {
			return failingRunPlanLookup(fmt.Sprintf("-run-log %s: %v", inputs.RunLogPath, readErr))
		}
		last, found = record, ok
	}
	return execution.ResolveFromReceipts(store, runKey, last, found)
}
