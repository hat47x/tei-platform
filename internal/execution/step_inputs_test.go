package execution_test

import (
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// inputFilterWorld declares two capabilities with different inputs, so one
// supplied value is declared by one step and not by the other.
func inputFilterWorld() ir.World {
	return ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Capabilities: []semantic.Capability{
			{ID: "sales.close", Inputs: []semantic.Parameter{{Name: "order"}}},
			{ID: "sales.notify", Inputs: []semantic.Parameter{{Name: "recipient"}}},
		},
		RunPlans: []semantic.RunPlan{{
			ID:         "sales.mixed",
			Operations: []core.CanonicalID{"sales.close", "sales.notify"},
			Autonomy:   "attended",
		}},
	}}}
}

// applicationWithInputPatterns declares one command pattern per capability, so
// the boundary can resolve each step.
func applicationWithInputPatterns() application.Application {
	command := func(id core.CanonicalID, attribute core.CanonicalID) application.InteractionCommand {
		return application.InteractionCommand{
			Capability: id,
			Inputs: []application.CommandInputBinding{{
				Name:      string(attribute),
				Attribute: attribute,
			}},
		}
	}
	return application.Application{
		ID: "app",
		Patterns: []application.Pattern{
			{
				ID:         "app.close_command",
				Kind:       application.PatternCommand,
				Capability: "sales.close",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{
					command("sales.close", "sales.order"),
				}},
			},
			{
				ID:         "app.notify_command",
				Kind:       application.PatternCommand,
				Capability: "sales.notify",
				Interaction: &application.Interaction{Commands: []application.InteractionCommand{
					command("sales.notify", "sales.recipient"),
				}},
			},
		},
	}
}

// TestEachStepReportsTheInputsItWillNotRead fixes the reader's side of the
// per-step filtering: a value declared by another step is named under this step
// as "not read here", so the drop is visible instead of silent.
func TestEachStepReportsTheInputsItWillNotRead(t *testing.T) {
	world := inputFilterWorld()
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      world.Semantics[0].RunPlans[0],
		KeyValues: []string{"2026-10"},
		World:     world,
		Values:    map[string]string{"order": "O-1", "recipient": "R-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	byOperation := map[string]execution.PreflightStep{}
	for _, step := range out.Steps {
		byOperation[step.Operation] = step
	}
	closing := byOperation["sales.close"]
	if len(closing.InputsNotRead) != 1 || closing.InputsNotRead[0] != "recipient" {
		t.Fatalf("sales.close reports %v, want recipient (the other step's input)", closing.InputsNotRead)
	}
	notify := byOperation["sales.notify"]
	if len(notify.InputsNotRead) != 1 || notify.InputsNotRead[0] != "order" {
		t.Fatalf("sales.notify reports %v, want order", notify.InputsNotRead)
	}
}

// TestAStepWithNoExtraInputsReportsNone fixes the narrow side: a supplied value
// the step does declare is not reported, so the field does not become noise.
func TestAStepWithNoExtraInputsReportsNone(t *testing.T) {
	world := inputFilterWorld()
	plan := semantic.RunPlan{ID: "sales.only_close", Operations: []core.CanonicalID{"sales.close"}, Autonomy: "attended"}
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      plan,
		KeyValues: []string{"2026-10"},
		World:     world,
		Values:    map[string]string{"order": "O-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Steps) != 1 {
		t.Fatalf("steps=%+v", out.Steps)
	}
	if len(out.Steps[0].InputsNotRead) != 0 {
		t.Fatalf("a declared value was reported as unread: %v", out.Steps[0].InputsNotRead)
	}
}

// TestWithoutValuesNothingIsReported fixes "not checked" vs "everything is
// read": a preflight that was given no values reports no unread input.
func TestWithoutValuesNothingIsReported(t *testing.T) {
	world := inputFilterWorld()
	out, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      world.Semantics[0].RunPlans[0],
		KeyValues: []string{"2026-10"},
		World:     world,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range out.Steps {
		if len(step.InputsNotRead) != 0 {
			t.Fatalf("step %s reported unread inputs without being given any: %v", step.Operation, step.InputsNotRead)
		}
	}
}

// TestTheRequestCarriesOnlyDeclaredInputs fixes the runner's side: the command
// request for one step carries only the names that step's capability declares.
func TestTheRequestCarriesOnlyDeclaredInputs(t *testing.T) {
	world := inputFilterWorld()
	// A declared command pattern is what the boundary resolves a step to.
	world.Applications = append(world.Applications, applicationWithInputPatterns())
	commands := execution.NewPlanCommands(world, "app")
	request, err := commands.Request("sales.close", map[string]string{"order": "O-1", "recipient": "R-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Inputs) != 1 {
		t.Fatalf("inputs=%v, want only the declared order", request.Inputs)
	}
	if request.Inputs["order"] != "O-1" {
		t.Fatalf("order=%q", request.Inputs["order"])
	}
	if _, ok := request.Inputs["recipient"]; ok {
		t.Fatalf("the request carried an input the capability does not declare: %v", request.Inputs)
	}
}

// The Request filter also carries a command's declared expected-state binding.
// These names come from the selected pattern, not from the capability, so a
// filter that reads only the capability would drop them before the boundary
// could require the precondition.
func TestTheRequestCarriesDeclaredExpectedState(t *testing.T) {
	world := inputFilterWorld()
	world.Applications = []application.Application{{
		ID: "app",
		Patterns: []application.Pattern{{
			ID:   "app.close_record",
			Kind: application.PatternRecord,
			Data: "sales.order",
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
				Capability: "sales.close",
				Inputs: []application.CommandInputBinding{
					{Name: "order", Attribute: "sales.order.order_id"},
					{Name: "expected_status", Attribute: "sales.order.status", Expected: true},
				},
			}}},
		}},
	}}
	commands := execution.NewPlanCommands(world, "app")
	request, err := commands.Request("sales.close", map[string]string{
		"order": "O-1", "expected_status": "open", "recipient": "R-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Inputs) != 2 || request.Inputs["order"] != "O-1" || request.Inputs["expected_status"] != "open" {
		t.Fatalf("inputs=%v, want order and expected_status", request.Inputs)
	}
	if _, ok := request.Inputs["recipient"]; ok {
		t.Fatalf("the request carried an undeclared value: %v", request.Inputs)
	}
	plan := world.Semantics[0].RunPlans[0]
	if undeclared := execution.UndeclaredOperationInputs(world, plan, map[string]string{
		"order": "O-1", "expected_status": "open", "recipient": "R-1",
	}); len(undeclared) != 0 {
		t.Fatalf("the declared expected-state name was refused as undeclared: %v", undeclared)
	}
	found := false
	for _, name := range execution.DeclaredInputNames(world, plan) {
		if name == "expected_status" {
			found = true
		}
	}
	if !found {
		t.Fatal("DeclaredInputNames does not name the command's expected-state input")
	}
}
