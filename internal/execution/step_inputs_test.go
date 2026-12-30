package execution_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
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

// readValueWorld is a plan of four steps: a create of a log line, an update of
// an order, an update of a stock whose Data declares a version, and a step that
// saves nothing.
func readValueWorld() (ir.World, semantic.RunPlan) {
	data := func(id core.CanonicalID, names ...core.CanonicalID) (semantic.Data, persistence.Mapping) {
		declared, mapping := semantic.Data{ID: id}, persistence.Mapping{SemanticData: id}
		for _, name := range names {
			declared.Attributes = append(declared.Attributes, semantic.Attribute{ID: id + "." + name})
			mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{Attribute: id + "." + name, Column: string(name)})
		}
		return declared, mapping
	}
	order, orderMapping := data("sales.order", "status")
	stock, stockMapping := data("sales.stock", "status", "revision")
	log, logMapping := data("sales.log", "status")
	stockMapping.VersionAttribute = "sales.stock.revision"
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
	return world, plan
}

// One value map serves every step, but a create refuses any read value and an
// update refuses one of another Data. Each step gets only what its own effect
// compares; a name no step compares is still refused before the first step.
func TestEachStepGetsOnlyTheReadValuesItsEffectCompares(t *testing.T) {
	world, plan := readValueWorld()
	values := map[string]string{
		"expected:sales.order.status": "open",
		"expected:sales.stock.status": "open",
		"expected_version":            "3",
		"expected:status":             "open",
	}
	commands := execution.NewPlanCommands(world, "app")
	for operation, want := range map[core.CanonicalID][]string{
		"sales.add_log": nil,
		"sales.close":   {"expected:sales.order.status", "expected:status"},
		"sales.count":   {"expected:sales.stock.status", "expected:status", "expected_version"},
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

// runReadValuePlan runs the plan through the command boundary and returns the
// capabilities its executor was asked to run.
func runReadValuePlan(world ir.World, plan semantic.RunPlan, values map[string]string, journal execution.Journal) ([]core.CanonicalID, []execution.StepResult, error) {
	executor := &recordingExecutor{}
	_, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan: plan, World: world, Values: values, Journal: journal, Commands: execution.NewPlanCommands(world, "app"),
		Invoker: command.Invoker{World: world, Executor: executor, Authorizer: command.ReferenceAuthorizer{}},
	})
	var ran []core.CanonicalID
	for _, request := range executor.got {
		ran = append(ran, request.Capability)
	}
	return ran, steps, err
}

// A capability that declares a reserved name as its own input is refused at its
// step whatever it saves, so the plan is refused before the steps before it.
func TestAReservedNameDeclaredAsAnInputStopsThePlanBeforeItsFirstStep(t *testing.T) {
	world, plan := readValueWorld()
	slices.Reverse(plan.Operations)
	world.Semantics[0].Capabilities[0].Inputs = []semantic.Parameter{{Name: "expected_version"}} // sales.add_log, a create
	ran, _, err := runReadValuePlan(world, plan, map[string]string{"expected_version": "3"}, runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")})
	if err == nil || !strings.Contains(err.Error(), "name collision") || len(ran) != 0 {
		t.Fatalf("err=%v ran=%v, want the collision refused before any step", err, ran)
	}
}

// A contradiction the input alone shows is refused before the first step: found
// at its own step, it would leave what the steps before it saved (#1127).
func TestAContradictionInTheReadValuesStopsThePlanBeforeItsFirstStep(t *testing.T) {
	world, plan := readValueWorld()
	for _, c := range []struct {
		name   string
		values map[string]string
		want   string // empty when every step runs
	}{
		{"each Data states its own", map[string]string{"expected:sales.order.status": "open", "expected_null:sales.stock.status": "", "expected_version": "3"}, ""},
		{"a local name shared by two Data", map[string]string{"expected:status": "open", "expected_version": "3"}, ""},
		{"the same value under two names", map[string]string{"expected:status": "open", "expected:sales.stock.status": "open", "expected_version": "3"}, ""},
		{"the same version under two names", map[string]string{"expected:sales.stock.revision": "3", "expected_version": "3"}, ""},
		{"no version is left to the step", map[string]string{"expected:sales.order.status": "open"}, ""},
		{"value and NULL under two names", map[string]string{"expected:status": "open", "expected_null:sales.stock.status": "", "expected_version": "3"}, "both a value and NULL"},
		{"value and NULL under one name", map[string]string{"expected:sales.stock.status": "open", "expected_null:sales.stock.status": "", "expected_version": "3"}, "both as a value and as NULL"},
		{"two values under two names", map[string]string{"expected:status": "open", "expected:sales.stock.status": "shut", "expected_version": "3"}, "different values"},
		{"NULL with a value", map[string]string{"expected_null:sales.stock.status": "open", "expected_version": "3"}, "NULL has none"},
		{"two versions", map[string]string{"expected:sales.stock.revision": "2", "expected_version": "3"}, "two different business versions"},
		{"the version twice", map[string]string{"expected_version": "3", "expectedVersion": "3"}, "more than once"},
		{"a version that is NULL", map[string]string{"expected_null:sales.stock.revision": ""}, "cannot be expected NULL"},
		{"a value for no attribute", map[string]string{"expected:": "open"}, "names no attribute"},
		{"NULL for no attribute", map[string]string{"expected_null:": ""}, "names no attribute"},
	} {
		t.Run(c.name, func(t *testing.T) {
			journal := runlog.File{Path: filepath.Join(t.TempDir(), "run.jsonl")}
			_, preflightErr := execution.PreflightRun(execution.PreflightRequest{Plan: plan, World: world, Values: c.values})
			ran, steps, runErr := runReadValuePlan(world, plan, c.values, journal)
			_, recorded, err := journal.Last(runlog.RunKey(string(plan.ID), nil))
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" {
				if preflightErr != nil || runErr != nil || !slices.Equal(ran, plan.Operations) {
					t.Fatalf("preflight=%v run=%v ran=%v steps=%+v, want every step", preflightErr, runErr, ran, steps)
				}
				return
			}
			for _, err := range []error{preflightErr, runErr} {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("err=%v, want %q", err, c.want)
				}
			}
			if len(ran) != 0 || len(steps) != 0 || recorded {
				t.Errorf("ran=%v steps=%v recorded=%v, want nothing run and nothing recorded", ran, steps, recorded)
			}
		})
	}
}
