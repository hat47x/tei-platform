package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// The characterizations here fix which attempt a lookup asks about. The owner's
// independent review on #9028 showed the failure: attempt 1 sends and leaves the
// effect unknown, attempt 2 only looks and stops, and attempt 3 that asks "the
// previous attempt" finds nothing and runs the step again. The sender is attempt
// 1, and the record now says so.

// senderRunKey is the run key used by the receipts in these tests.
func senderRunKey() string {
	return runlog.RunKey("organization.case_transfer", []string{"CASE-S"})
}

func senderPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "organization.case_transfer",
		Operations: []core.CanonicalID{"organization.case.transfer"},
		Autonomy:   "attended",
	}
}

// seedReceipt writes one observed receipt for an attempt through the same
// lifecycle the runner writes.
func seedReceipt(t *testing.T, store *command.DurableLifecycle, attempt int, stage command.Stage, outcome string) {
	t.Helper()
	commandID := execution.ReceiptKeys(senderRunKey(), attempt)("organization.case.transfer")
	if _, err := store.Dispatch(commandID, "test", attempt); err != nil {
		t.Fatalf("dispatch attempt %d: %v", attempt, err)
	}
	switch stage {
	case command.StageUnknown:
		if err := store.MarkUnknown(commandID, "test", attempt, "the sender did not answer"); err != nil {
			t.Fatal(err)
		}
	default:
		if err := store.Observe(commandID, "test", attempt, outcome); err != nil {
			t.Fatal(err)
		}
	}
}

// TestALookupOnlyAttemptIsNotMistakenForTheSender fixes the owner's
// counterexample: with the sender recorded as attempt 1 and the newest record
// being a lookup-only attempt 2, the resolver asks attempt 1 and does not release
// the step.
func TestALookupOnlyAttemptIsNotMistakenForTheSender(t *testing.T) {
	store, err := command.OpenDurableLifecycle(t.TempDir() + "/lifecycle.json")
	if err != nil {
		t.Fatal(err)
	}
	seedReceipt(t, store, 1, command.StageUnknown, "")

	// The newest record is attempt 2, which only looked and stopped. It names
	// attempt 1 as the sender of the unknown effect.
	last := runlog.Record{
		RunKey:             senderRunKey(),
		PlanID:             "organization.case_transfer",
		Attempt:            2,
		Status:             runlog.Blocked,
		Unresolved:         []string{"organization.case.transfer"},
		UnresolvedAttempts: map[string]int{"organization.case.transfer": 1},
	}
	resolver := execution.ResolveFromReceipts(store, senderRunKey(), last, true)
	_, resolveErr := resolver(context.Background(), "organization.case.transfer")
	if resolveErr == nil {
		t.Fatal("an unknown sender attempt was read as a clean answer; it must block")
	}
	if !strings.Contains(resolveErr.Error(), "attempt 1") {
		t.Fatalf("the error does not name the attempt it asked: %v", resolveErr)
	}

	// A lookup at the wrong identity finds no receipt. It must now stop too,
	// but cannot answer about the sender's receipt.
	wrong := execution.ResolveFromLifecycle(store, execution.ReceiptKeys(senderRunKey(), 2))
	if resolution, err := wrong(context.Background(), "organization.case.transfer"); resolution != "" || err == nil || !strings.Contains(err.Error(), "no lifecycle receipt") {
		t.Fatalf("the wrong identity must not release the step: resolution=%q err=%v", resolution, err)
	}
}

// TestTheSenderReceiptAnswersTheLookup distinguishes a committed receipt
// from missing evidence about a recorded sender.
func TestTheSenderReceiptAnswersTheLookup(t *testing.T) {
	store, err := command.OpenDurableLifecycle(t.TempDir() + "/lifecycle.json")
	if err != nil {
		t.Fatal(err)
	}
	seedReceipt(t, store, 1, command.StageObserved, command.OutcomeCommitted)
	last := runlog.Record{
		RunKey:             senderRunKey(),
		PlanID:             "organization.case_transfer",
		Attempt:            2,
		Status:             runlog.Blocked,
		Unresolved:         []string{"organization.case.transfer"},
		UnresolvedAttempts: map[string]int{"organization.case.transfer": 1},
	}
	emptyStore, err := command.OpenDurableLifecycle(t.TempDir() + "/empty-lifecycle.json")
	if err != nil {
		t.Fatal(err)
	}
	missing := execution.ResolveFromReceipts(emptyStore, senderRunKey(), last, true)
	if resolution, err := missing(context.Background(), "organization.case.transfer"); resolution != "" || err == nil || !strings.Contains(err.Error(), "sending attempt 1") {
		t.Fatalf("a missing receipt must leave the effect unknown: resolution=%q err=%v", resolution, err)
	}

	resolver := execution.ResolveFromReceipts(store, senderRunKey(), last, true)
	resolution, resolveErr := resolver(context.Background(), "organization.case.transfer")
	if resolveErr != nil {
		t.Fatalf("a committed receipt was not answered: %v", resolveErr)
	}
	if resolution != execution.ResolutionApplied {
		t.Fatalf("resolution=%q, want applied", resolution)
	}

	// A record that predates the field cannot say which attempt sent, so the
	// answer is an error rather than a clean "not applied".
	withoutField := runlog.Record{
		RunKey:     senderRunKey(),
		PlanID:     "organization.case_transfer",
		Attempt:    2,
		Status:     runlog.Blocked,
		Unresolved: []string{"organization.case.transfer"},
	}
	if _, err := execution.ResolveFromReceipts(store, senderRunKey(), withoutField, true)(context.Background(), "organization.case.transfer"); err == nil {
		t.Fatal("a record without the sending attempt was read as a clean answer")
	}

	// No record at all: nothing was dispatched under the run, so not applied.
	if resolution, err := execution.ResolveFromReceipts(store, senderRunKey(), runlog.Record{}, false)(context.Background(), "organization.case.transfer"); err != nil || resolution != execution.ResolutionNotApplied {
		t.Fatalf("a run with no record answered resolution=%q err=%v", resolution, err)
	}
}
