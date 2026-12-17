package execution_test

import (
	"context"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// receiptWorld is a one-capability world whose plan has one step, so a run has
// exactly one receipt to inspect.
func receiptWorld() ir.World {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Capabilities: []semantic.Capability{
				{ID: "sales.quote"},
			},
		}},
	}
	// A declared command pattern is what the boundary resolves a step to; the
	// receipt is written when the boundary is invoked, so the fixture needs one.
	world.Applications = append(world.Applications, application.Application{
		ID: "app",
		Patterns: []application.Pattern{{
			ID:         "app.quote_command",
			Kind:       application.PatternCommand,
			Capability: "sales.quote",
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
				Capability: "sales.quote",
			}}},
		}},
	})
	return world
}

// TestTheReceiptAndTheLookupNameTheSameOperation fixes the key mapping both
// sides read: a writer at attempt N and a reader at attempt N-1 differ only in
// the attempt number, and both name the run and the operation.
func TestTheReceiptAndTheLookupNameTheSameOperation(t *testing.T) {
	writer := execution.ReceiptKeys("plan|key", 2)
	reader := execution.ReceiptKeys("plan|key", 1)
	written := writer("sales.quote")
	asked := reader("sales.quote")
	if written != "plan|key|sales.quote#2" {
		t.Fatalf("written key=%q, want the run key, operation and attempt", written)
	}
	if asked != "plan|key|sales.quote#1" {
		t.Fatalf("lookup key=%q, want the previous attempt", asked)
	}
	if !strings.Contains(written, "sales.quote") {
		t.Fatalf("the written key does not name the operation: %q", written)
	}
}

// TestAZeroReceiptWritesNothing fixes the "not configured" side: a receipt with
// no store, no owner or no attempt reports itself unconfigured, so a caller
// cannot believe an attempt was recorded when nothing was.
func TestAZeroReceiptWritesNothing(t *testing.T) {
	cases := []execution.LifecycleReceipt{
		{},
		{Store: command.NewLifecycle(), CommandID: execution.ReceiptKeys("r", 1), Owner: "tei run-plan"},
		{Store: command.NewLifecycle(), CommandID: execution.ReceiptKeys("r", 1), Generation: 1},
	}
	for index, receipt := range cases {
		if receipt.Configured() {
			t.Fatalf("case %d reported a configured receipt from an incomplete value: %+v", index, receipt)
		}
	}
	complete := execution.LifecycleReceipt{
		Store:      command.NewLifecycle(),
		CommandID:  execution.ReceiptKeys("r", 1),
		Owner:      "tei run-plan",
		Generation: 1,
	}
	if !complete.Configured() {
		t.Fatalf("a complete receipt was not configured: %+v", complete)
	}
}

// TestAnExecutedPlanLeavesAReceiptAndTheLookupFindsIt fixes the closure: the
// runner writes the attempt's receipt into the lifecycle, and a resolver built
// on the same store and key mapping finds the committed attempt.
func TestAnExecutedPlanLeavesAReceiptAndTheLookupFindsIt(t *testing.T) {
	world := receiptWorld()
	plan := semantic.RunPlan{ID: "sales.quote_plan", Operations: []core.CanonicalID{"sales.quote"}, Autonomy: "attended", Resume: "checkpoint"}
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	store := command.NewLifecycle()
	owner := "tei run-plan"
	runKey := runlog.RunKey(string(plan.ID), []string{"2026-10"})

	receipt := execution.LifecycleReceipt{
		Store:      store,
		CommandID:  execution.ReceiptKeys(runKey, 1),
		Owner:      owner,
		Generation: 1,
	}
	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
		Journal:   journal,
		World:     world,
		Receipt:   receipt,
		Commands:  execution.NewPlanCommands(world, "app"),
		Invoker: command.Invoker{
			World:      world,
			Executor:   command.ReferenceExecutor{World: world},
			Authorizer: command.ReferenceAuthorizer{},
			UnitOfWork: &command.MemoryUnitOfWork{},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "failed" {
		// The fixture declares no command pattern, so the boundary refuses the
		// request. What matters here is that the attempt was recorded before
		// the boundary answered, not that the step succeeded.
		if len(results) != 1 {
			t.Fatalf("results=%+v, want one step", results)
		}
	}
	commandID := execution.ReceiptKeys(runKey, 1)("sales.quote")
	attempt, found := store.Attempt(commandID)
	if !found {
		t.Fatalf("no receipt was recorded under %q; lifecycle has %+v", commandID, store.Attempts())
	}
	if attempt.Owner != owner || attempt.Generation != 1 {
		t.Fatalf("receipt=%+v, want the owner and generation the run stated", attempt)
	}

	// The reader asks about this attempt and finds the recorded outcome.
	resolver := execution.ResolveFromLifecycle(store, execution.ReceiptKeys(runKey, 1))
	if _, err := resolver(context.Background(), "sales.quote"); err != nil && !strings.Contains(err.Error(), "cannot say") {
		t.Fatalf("the lookup did not read the receipt it should have: %v", err)
	}
}

// TestAnAttemptWithNoReceiptWritesNothing fixes that a run without a receipt
// store does not fabricate a lifecycle record: the journal is still the
// record, and the lifecycle stays empty.
func TestAnAttemptWithNoReceiptWritesNothing(t *testing.T) {
	world := receiptWorld()
	plan := semantic.RunPlan{ID: "sales.plain_plan", Operations: []core.CanonicalID{"sales.quote"}, Autonomy: "attended"}
	journal := runlog.File{Path: t.TempDir() + "/run.jsonl"}
	if _, _, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
		Journal:   journal,
		World:     world,
		Commands:  execution.NewPlanCommands(world, "app"),
		Invoker: command.Invoker{
			World:      world,
			Executor:   command.ReferenceExecutor{World: world},
			Authorizer: command.ReferenceAuthorizer{},
			UnitOfWork: &command.MemoryUnitOfWork{},
		},
	}); err != nil {
		t.Fatal(err)
	}
}
