package execution_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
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

// The Request filter carries the reserved check-input namespace along with the
// capability's parameters. These names come from the operation contract, not
// from a pattern declaration, so dropping them would lose the precondition
// before the Command boundary can move them to Request.ExpectedState/Version.
func TestTheRequestCarriesReservedCheckInputs(t *testing.T) {
	world := inputFilterWorld()
	world.Semantics[0].Capabilities[0].Effect = &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"}
	world.Semantics[0].Data = []semantic.Data{{ID: "sales.order", Attributes: []semantic.Attribute{{ID: "sales.order.status"}, {ID: "sales.order.version"}}}}
	world.Persistence = []persistence.Mapping{{
		SemanticData: "sales.order", VersionAttribute: "sales.order.version",
		Columns: []persistence.ColumnMapping{{Attribute: "sales.order.status", Column: "status"}, {Attribute: "sales.order.version", Column: "version"}},
	}}
	world.Applications = append(world.Applications, applicationWithInputPatterns())
	commands := execution.NewPlanCommands(world, "app")
	request, err := commands.Request("sales.close", map[string]string{
		"order":                       "O-1",
		"expectedVersion":             "7",
		"expected:sales.order.status": "open",
		"recipient":                   "R-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(request.Inputs) != 3 {
		t.Fatalf("inputs=%v, want the capability input and the two reserved check inputs", request.Inputs)
	}
	if request.Inputs["order"] != "O-1" || request.Inputs["expectedVersion"] != "7" || request.Inputs["expected:sales.order.status"] != "open" {
		t.Fatalf("inputs=%v, want the values unchanged", request.Inputs)
	}
	onlyClose := semantic.RunPlan{ID: "sales.only_close", Operations: []core.CanonicalID{"sales.close"}, Autonomy: "attended"}
	if undeclared := execution.UndeclaredOperationInputs(world, onlyClose, map[string]string{
		"expectedVersion": "7", "expected:sales.order.status": "open",
	}); len(undeclared) != 0 {
		t.Fatalf("the reserved check inputs were refused as undeclared: %v", undeclared)
	}
	if undeclared := execution.UndeclaredOperationInputs(world, onlyClose, map[string]string{"recipient": "R-1"}); len(undeclared) != 1 || undeclared[0] != "recipient" {
		t.Fatalf("undeclared=%v, want only the ordinary undeclared value recipient", undeclared)
	}
}

// One value map serves every step, but a create refuses any read value and an
// update refuses one of another Data. Each step gets only what its own effect
// compares; a name no step compares is still refused before the first step.
func TestEachStepGetsOnlyTheReadValuesItsEffectCompares(t *testing.T) {
	data := func(id core.CanonicalID) (semantic.Data, persistence.Mapping) {
		status := id + ".status"
		return semantic.Data{ID: id, Attributes: []semantic.Attribute{{ID: status}}},
			persistence.Mapping{SemanticData: id, Columns: []persistence.ColumnMapping{{Attribute: status, Column: "status"}}}
	}
	order, orderMapping := data("sales.order")
	stock, stockMapping := data("sales.stock")
	log, logMapping := data("sales.log")
	stockMapping.VersionAttribute = "sales.stock.status"
	capability := func(id, target core.CanonicalID, kind semantic.DataEffectKind) semantic.Capability {
		return semantic.Capability{ID: id, Effect: &semantic.DataEffect{Kind: kind, Data: target}}
	}
	world := ir.World{
		Semantics: []semantic.Namespace{{ID: "sales", Data: []semantic.Data{order, stock, log}, Capabilities: []semantic.Capability{
			capability("sales.add_log", "sales.log", semantic.DataEffectCreate),
			capability("sales.close", "sales.order", semantic.DataEffectUpdate),
			capability("sales.count", "sales.stock", semantic.DataEffectUpdate),
			{ID: "sales.look"},
		}}},
		Persistence: []persistence.Mapping{orderMapping, stockMapping, logMapping},
	}
	app := application.Application{ID: "app"}
	plan := semantic.RunPlan{ID: "sales.mixed", Autonomy: "attended"}
	for _, item := range world.Semantics[0].Capabilities {
		app.Patterns = append(app.Patterns, application.Pattern{ID: "app." + item.ID, Kind: application.PatternCommand, Capability: item.ID})
		plan.Operations = append(plan.Operations, item.ID)
	}
	world.Applications = []application.Application{app}
	values := map[string]string{
		"expected:sales.order.status":      "open",
		"expected_null:sales.stock.status": "",
		"expected_version":                 "3",
		"expected:status":                  "open",
	}
	commands := execution.NewPlanCommands(world, "app")
	for operation, want := range map[core.CanonicalID][]string{
		"sales.add_log": nil,
		"sales.close":   {"expected:sales.order.status", "expected:status"},
		"sales.count":   {"expected:status", "expected_null:sales.stock.status", "expected_version"},
		"sales.look":    nil,
	} {
		request, err := commands.Request(operation, values)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Sorted(maps.Keys(request.Inputs)); !slices.Equal(got, want) {
			t.Errorf("%s gets %v, want %v", operation, got, want)
		}
	}
	if got := execution.UndeclaredOperationInputs(world, plan, values); len(got) != 0 {
		t.Errorf("a name some step compares was refused: %v", got)
	}
	values["expected:sales.order.stauts"] = "open"
	if got := execution.UndeclaredOperationInputs(world, plan, values); !slices.Equal(got, []string{"expected:sales.order.stauts"}) {
		t.Errorf("undeclared=%v, want the misspelt read value", got)
	}
	_, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{Plan: plan, Commands: commands, World: world, Values: values})
	if err == nil || !strings.Contains(err.Error(), "expected:sales.order.stauts") || len(steps) != 0 {
		t.Errorf("steps=%v err=%v, want the run refused before its first step", steps, err)
	}
}
