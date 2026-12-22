package main

import (
	"fmt"
	"strings"

	"tei/internal/command"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// runPlanInFlight is the run-record source the singleton declaration is checked
// against. The run journal already holds every record, so it is the seat that can
// answer; without a journal there is nothing to check, and the answer says so
// instead of reporting a free run.
func runPlanInFlight(journal execution.Journal) execution.RunRecords {
	if journal == nil {
		return nil
	}
	if records, ok := journal.(execution.RunRecords); ok {
		return records
	}
	return nil
}

// runPlanLifecycleStore opens the durable command lifecycle a run names, or
// returns nil for the optional preflight reader if it is absent or unreadable.
// The execution writer opens the requested store separately and must return
// errors rather than falling back to execution without receipts.
func runPlanLifecycleStore(path string) command.StageLifecycle {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	store, err := command.OpenDurableLifecycle(path)
	if err != nil {
		return nil
	}
	return store
}

// runPlanReceipt builds the receipt writer for one attempt of one run.
//
// The key mapping is execution.ReceiptKeys, the same function the resolver uses
// for the previous attempt, so a writer and a reader agree about one
// operation's command identity. An attempt below one writes nothing: a plan
// that is not starting an attempt has no receipt to record.
func runPlanReceipt(path string, attempt int, plan semantic.RunPlan, keyValues []string) (execution.LifecycleReceipt, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return execution.LifecycleReceipt{}, nil
	}
	store, err := command.OpenDurableLifecycle(path)
	if err != nil {
		return execution.LifecycleReceipt{}, fmt.Errorf("-lifecycle %s: %w", path, err)
	}
	if attempt < 1 {
		return execution.LifecycleReceipt{}, nil
	}
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	return execution.LifecycleReceipt{
		Store:      store,
		CommandID:  execution.ReceiptKeys(runKey, attempt),
		Owner:      "tei run-plan",
		Generation: attempt,
	}, nil
}
