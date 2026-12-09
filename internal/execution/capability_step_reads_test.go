package execution_test

import (
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/execution"
	"tei/internal/semantic"
)

// TestAPlanStepRecordsWhatItsDeclaredInputsRead checks the D0 "variables" half
// through the real execution path: the step records what each declared input
// read, and the value it read.
//
// Three declared inputs give the three states the design keeps apart: one read
// with a value, one read as empty, and one not read at all.
func TestAPlanStepRecordsWhatItsDeclaredInputsRead(t *testing.T) {
	world := shopWorld()
	// Extend the capability with three inputs: one the caller supplies, one
	// the caller supplies as empty, and one the caller leaves out.
	world.Semantics[0].Capabilities[0].Inputs = []semantic.Parameter{
		{Name: "order", Type: "std.identifier"},
		{Name: "note", Type: "std.text"},
		{Name: "coupon", Type: "std.code"},
	}
	world.Applications[0].Patterns[0].Interaction.Commands[0].Inputs = []application.CommandInputBinding{
		{Name: "order", Attribute: "sales.order.order_id"},
		{Name: "note", Attribute: "sales.order.order_id"},
		{Name: "coupon", Attribute: "sales.order.order_id"},
	}

	journal := &runJournal{}
	executor := &recordingExecutor{result: command.Result{
		Outcome: &semantic.Outcome{Name: "submitted", Payload: "sales.order"},
	}}
	commands := execution.NewPlanCommands(world, "order_entry")
	invoker := command.Invoker{
		World:      world,
		Executor:   executor,
		Authorizer: command.ReferenceAuthorizer{},
	}
	runner := execution.CapabilityStepRunner{
		Commands: commands,
		Invoker:  invoker,
		Values: map[string]string{
			// `note` is supplied as empty: it was read, as "".
			"order": "ORD-1",
			"note":  "",
			// `coupon` is not supplied: it was not read.
		},
	}

	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      submitPlan(),
		KeyValues: []string{"ORD-1"},
		Journal:   journal,
		Commands:  runner.Commands,
		Invoker:   runner.Invoker,
		Values:    runner.Values,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results=%d", len(results))
	}
	reads := results[0].Reads
	if len(reads) != 3 {
		t.Fatalf("the step recorded %d reads, want 3: %+v", len(reads), reads)
	}
	// A read with a value is carried with the value and the declared type.
	if reads[0].Name != "order" || reads[0].Value != "ORD-1" || reads[0].Unread {
		t.Fatalf("the supplied read is wrong: %+v", reads[0])
	}
	if reads[0].Type != "std.identifier" {
		t.Fatalf("the supplied read does not carry the declared type: %+v", reads[0])
	}
	// A read as empty is a value that was read, so Unread must stay false.
	if reads[1].Name != "note" || reads[1].Value != "" || reads[1].Unread {
		t.Fatalf("the empty read is wrong: %+v", reads[1])
	}
	if reads[1].Type != "std.text" {
		t.Fatalf("the empty read does not carry the declared type: %+v", reads[1])
	}
	// Not read at all is a different statement from a value that was read as
	// empty, and the value must stay empty.
	if reads[2].Name != "coupon" || !reads[2].Unread || reads[2].Value != "" {
		t.Fatalf("the unread input is wrong: %+v", reads[2])
	}
	if reads[2].Type != "std.code" {
		t.Fatalf("the unread input does not carry the declared type: %+v", reads[2])
	}
}

// TestAnUnresolvedStepCarriesItsReadsIntoTheJournal checks the journal records
// the reads with the answers, so the observation can report what each declared
// input had when the step ran.
func TestAnUnresolvedStepCarriesItsReadsIntoTheJournal(t *testing.T) {
	world := shopWorld()
	journal := &runJournal{}
	// An unknown effect makes the run record the operation as unresolved
	// instead of repeating a write that may have landed.
	executor := &recordingExecutor{err: &command.ExecutionError{
		EffectUnknown: true,
	}}
	commands := execution.NewPlanCommands(world, "order_entry")
	invoker := command.Invoker{
		World:      world,
		Executor:   executor,
		Authorizer: command.ReferenceAuthorizer{},
	}
	runner := execution.CapabilityStepRunner{
		Commands: commands,
		Invoker:  invoker,
		Values:   map[string]string{"order": "ORD-1"},
	}

	_, _, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      submitPlan(),
		KeyValues: []string{"ORD-1"},
		Journal:   journal,
		Commands:  runner.Commands,
		Invoker:   runner.Invoker,
		Values:    runner.Values,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(journal.records) == 0 {
		t.Fatal("the run recorded nothing")
	}
	last := journal.records[len(journal.records)-1]
	if len(last.StepResults) != 1 {
		t.Fatalf("the record carries %d answers, want 1", len(last.StepResults))
	}
	reads := last.StepResults[0].Reads
	if len(reads) != 1 {
		t.Fatalf("the record carries %d reads, want 1", len(reads))
	}
	if reads[0].Name != "order" || reads[0].Value != "ORD-1" || reads[0].Unread {
		t.Fatalf("the recorded read is wrong: %+v", reads[0])
	}
}
