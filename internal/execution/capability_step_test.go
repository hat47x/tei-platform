package execution_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
)

// The runner and the boundary meet here: a plan step goes through the command
// Invoker, which validates the typed inputs, authorizes the call, and reports
// the effect. The plan contributes the operation order and the journal; the
// boundary contributes the rules it already owns. Neither restates the other.

// shopWorld declares one capability served by one command pattern.
func shopWorld() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{
				ID:         "sales.order",
				Attributes: []semantic.Attribute{{ID: "sales.order.order_id", TypeRef: "std.identifier"}},
			}},
			Capabilities: []semantic.Capability{{
				ID:       "sales.submit",
				Symbol:   "submit",
				Inputs:   []semantic.Parameter{{Name: "order", Type: "std.identifier"}},
				Outcomes: []semantic.Outcome{{Name: "submitted", Payload: "sales.order"}},
				Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
			}},
		}},
		Applications: []application.Application{{
			ID:           "order_entry",
			SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{
				ID:   "order_entry.order_record",
				Kind: application.PatternRecord,
				Data: "sales.order",
				Interaction: &application.Interaction{
					Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}},
					Commands: []application.InteractionCommand{{
						Capability: "sales.submit",
						Inputs:     []application.CommandInputBinding{{Name: "order", Attribute: "sales.order.order_id"}},
					}},
				},
			}},
		}},
	}
}

// submitPlan runs the capability as the plan's single operation.
func submitPlan() semantic.RunPlan {
	return semantic.RunPlan{
		ID:         "sales.submit_plan",
		Operations: []core.CanonicalID{"sales.submit"},
		Key:        []core.CanonicalID{"sales.order.order_id"},
		Resume:     "none",
	}
}

// referenceRunner wires a plan to the command boundary with a recording
// executor, the reference authorizer and the shared journal.
func referenceRunner(t *testing.T, world ir.World, executor command.Executor, journal *runJournal) execution.CapabilityStepRunner {
	t.Helper()
	commands := execution.NewPlanCommands(world, "order_entry")
	invoker := command.Invoker{
		World:      world,
		Executor:   executor,
		Authorizer: command.ReferenceAuthorizer{},
	}
	return execution.CapabilityStepRunner{
		Commands: commands,
		Invoker:  invoker,
		Values:   map[string]string{"order": "ORD-1"},
	}
}

// recordingExecutor records the requests it received and answers with a fixed
// result.
type recordingExecutor struct {
	got     []command.Request
	result  command.Result
	err     error
	unknown bool
}

func (e *recordingExecutor) Execute(_ context.Context, request command.Request) (command.Result, error) {
	e.got = append(e.got, request)
	if e.err != nil {
		return command.Result{}, e.err
	}
	return e.result, nil
}

// TestAPlanStepRunsThroughTheCommandBoundary is the core case: the plan's
// operation reaches the executor as a validated command Request, and the run
// records the step as resolved.
func TestAPlanStepRunsThroughTheCommandBoundary(t *testing.T) {
	world := shopWorld()
	journal := &runJournal{}
	executor := &recordingExecutor{result: command.Result{
		Outcome:     &semantic.Outcome{Name: "submitted", Payload: "sales.order"},
		Effect:      &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
		Persistence: command.PersistenceResourceObserved,
	}}
	runner := referenceRunner(t, world, executor, journal)

	decision, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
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
	if decision.Action != runlog.Start {
		t.Fatalf("decision=%+v", decision)
	}
	if len(results) != 1 || results[0].Status != "resolved" {
		t.Fatalf("results=%+v", results)
	}
	// The decision contents ride with the answer: what the capability declared
	// and applied, and the independent observer's confirmation, in the
	// boundary's own words.
	if results[0].Decision == nil {
		t.Fatal("the step carries no decision contents")
	}
	if results[0].Decision.EffectKind != "update" || results[0].Decision.EffectData != "sales.order" {
		t.Fatalf("the decision does not name the effect: %+v", results[0].Decision)
	}
	if results[0].Decision.Persistence != "not-applicable" {
		t.Fatalf("the decision does not carry the confirmation: %+v", results[0].Decision)
	}
	// The journal carries the same decision contents.
	last := journal.records[len(journal.records)-1]
	if last.StepResults[0].Decision == nil || last.StepResults[0].Decision.EffectData != "sales.order" {
		t.Fatalf("the journal does not carry the decision: %+v", last.StepResults[0])
	}
	if len(executor.got) != 1 {
		t.Fatalf("the executor received %d calls", len(executor.got))
	}
	request := executor.got[0]
	if request.Application != "order_entry" || request.Pattern != "order_entry.order_record" || request.Capability != "sales.submit" {
		t.Fatalf("the request does not name the declared command: %+v", request)
	}
	if request.Inputs["order"] != "ORD-1" {
		t.Fatalf("inputs=%v", request.Inputs)
	}
}

// TestAnAmbiguousCapabilityIsReportedNotGuessed keeps the plan from picking a
// pattern by itself: two patterns that run the same capability is a declaration
// question the caller must answer.
func TestAnAmbiguousCapabilityIsReportedNotGuessed(t *testing.T) {
	world := shopWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID:   "order_entry.order_record_alt",
		Kind: application.PatternRecord,
		Data: "sales.order",
		Interaction: &application.Interaction{
			Commands: []application.InteractionCommand{{
				Capability: "sales.submit",
				Inputs:     []application.CommandInputBinding{{Name: "order", Attribute: "sales.order.order_id"}},
			}},
		},
	})
	journal := &runJournal{}
	runner := referenceRunner(t, world, &recordingExecutor{}, journal)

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
	if len(results) != 1 || results[0].Status != "failed" {
		t.Fatalf("results=%+v", results)
	}
	if !strings.Contains(results[0].Detail, "2 declared command patterns") {
		t.Fatalf("detail=%q does not name the ambiguity", results[0].Detail)
	}
}

// TestAMissingInputIsRejectedByTheBoundary keeps typed-input validation with
// the boundary: an input the caller did not supply stops the step as a
// rejection, not as a guessed value.
func TestAMissingInputIsRejectedByTheBoundary(t *testing.T) {
	world := shopWorld()
	journal := &runJournal{}
	runner := referenceRunner(t, world, &recordingExecutor{}, journal)
	runner.Values = map[string]string{}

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
	if len(results) != 1 || results[0].Status != "rejected" {
		t.Fatalf("results=%+v", results)
	}
	if !strings.Contains(results[0].Detail, "missing inputs") {
		t.Fatalf("detail=%q does not name the missing input", results[0].Detail)
	}
}

// TestAnUnknownEffectStopsTheRunBeforeASecondWrite is the recovery rule at the
// real boundary: an executor that reports an unknown effect leaves the step
// unresolved, and a second attempt refuses to repeat the write.
func TestAnUnknownEffectStopsTheRunBeforeASecondWrite(t *testing.T) {
	world := shopWorld()
	journal := &runJournal{}
	executor := &recordingExecutor{err: errors.New("provider lost the response after the write")}
	// Mark the error as one whose effect may have landed, the way a real
	// provider adapter does.
	runner := referenceRunner(t, world, unknownEffectExecutor{executor}, journal)

	first, _, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:      submitPlan(),
		KeyValues: []string{"ORD-1"},
		Journal:   journal,
		Commands:  runner.Commands,
		Invoker:   runner.Invoker,
		Values:    runner.Values,
	})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if first.Action != runlog.Start {
		t.Fatalf("first decision=%+v", first)
	}

	// A second run must not repeat the write.
	second, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:          submitPlan(),
		KeyValues:     []string{"ORD-1"},
		Journal:       journal,
		Commands:      runner.Commands,
		Invoker:       runner.Invoker,
		Values:        runner.Values,
		Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if second.Action != runlog.Refuse {
		t.Fatalf("second decision=%+v", second)
	}
	if len(results) != 0 && results[0].Status == "resolved" {
		t.Fatalf("the second run repeated the write: %+v", results)
	}
}

// unknownEffectExecutor wraps an executor and marks its error as one whose
// effect may have landed.
type unknownEffectExecutor struct {
	inner command.Executor
}

func (u unknownEffectExecutor) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	_, err := u.inner.Execute(ctx, request)
	if err != nil {
		return command.Result{}, command.NewUnknownExecutionError("PROVIDER_PARTIAL", err.Error(), err)
	}
	return command.Result{}, nil
}

// A commit that is known to have happened, with a required record lost after it,
// carries no unknown mark. The run must still not call it a refusal: a refused
// step may be sent again, and that would write the row twice.
func TestACommittedButUnrecordedStepIsNotCalledARefusal(t *testing.T) {
	journal := &runJournal{}
	runner := referenceRunner(t, shopWorld(), &recordingExecutor{err: committedUnrecorded{}}, journal)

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
	if len(results) != 1 || results[0].Status != "failed" || !results[0].EffectUnknown {
		t.Fatalf("results=%+v", results)
	}
}

type committedUnrecorded struct{}

func (committedUnrecorded) FailureCode() string            { return "COMMITTED_UNRECORDED" }
func (c committedUnrecorded) FailureMessage() string       { return c.Error() }
func (committedUnrecorded) FailureCause() error            { return nil }
func (committedUnrecorded) Error() string                  { return "committed, but the audit record was not stored" }
func (committedUnrecorded) Kind() failure.Kind             { return failure.TechnicalFailure }
func (committedUnrecorded) Retryable() failure.RetryPolicy { return failure.LookupFirst }
func (committedUnrecorded) HasEffectUnknown() bool         { return false }
