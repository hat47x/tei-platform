package main

import (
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
// returns nil when it names none. The same handle is used to read recorded
// attempts and to write this attempt's receipts, so "the attempt happened" and
// "the lookup found it" cannot come from different places.
//
// A store that cannot be opened is not returned here: the resolver reports the
// broken state file per operation, where the affected operation is named, and a
// writer that silently dropped receipts would be worse than none.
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
func runPlanReceipt(path string, attempt int, plan semantic.RunPlan, keyValues []string) execution.LifecycleReceipt {
	store := runPlanLifecycleStore(path)
	if store == nil || attempt < 1 {
		return execution.LifecycleReceipt{}
	}
	runKey := runlog.RunKey(string(plan.ID), keyValues)
	return execution.LifecycleReceipt{
		Store:      store,
		CommandID:  execution.ReceiptKeys(runKey, attempt),
		Owner:      "tei run-plan",
		Generation: attempt,
	}
}
