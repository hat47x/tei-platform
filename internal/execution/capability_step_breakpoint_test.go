package execution_test

import (
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/execution"
	"tei/internal/semantic"
)

// TestARunThroughCommandsStopsAtABreakpoint checks the CLI-side wiring: the
// breakpoints carried on PlanRunRequest reach the runner, and the run stops
// before an operation a breakpoint names.
func TestARunThroughCommandsStopsAtABreakpoint(t *testing.T) {
	world := shopWorld()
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

	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:        submitPlan(),
		KeyValues:   []string{"ORD-1"},
		Journal:     journal,
		Commands:    commands,
		Invoker:     invoker,
		Values:      map[string]string{"order": "ORD-1"},
		Breakpoints: execution.Breakpoints{"sales.submit"},
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Status != "blocked" {
		t.Fatalf("the run must stop at the breakpoint: %+v", results)
	}
	if !strings.Contains(results[0].Detail, "breakpoint") {
		t.Fatalf("the stopped step does not name the stop: %+v", results[0])
	}
	// The boundary was never reached: a stopped run does not run the
	// operation it was told to stop before.
	if len(executor.got) != 0 {
		t.Fatalf("the boundary must not run a stopped operation: %+v", executor.got)
	}
}

// TestARunThroughCommandsWithoutBreakpointsRuns checks the zero value: no
// breakpoints, the operation runs as before.
func TestARunThroughCommandsWithoutBreakpointsRuns(t *testing.T) {
	world := shopWorld()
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

	_, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      submitPlan(),
		KeyValues: []string{"ORD-1"},
		Journal:   journal,
		Commands:  commands,
		Invoker:   invoker,
		Values:    map[string]string{"order": "ORD-1"},
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(results) != 1 || results[0].Status != "resolved" {
		t.Fatalf("the run without breakpoints must run the operation: %+v", results)
	}
	if len(executor.got) != 1 {
		t.Fatalf("the boundary must run the operation: %+v", executor.got)
	}
}
