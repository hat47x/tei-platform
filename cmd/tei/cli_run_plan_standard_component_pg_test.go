package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/standardcomponent"
	"tei/internal/syntax"
	"tei/internal/validation"
	"tei/internal/workspace"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestStandardComponentBindingDrivesAPlanCommandAndPostgresReadback checks a
// deliberately narrow vertical slice: a resolved business-component input maps
// to the application's existing named CommandInputBinding, is supplied to the
// existing RunPlan command bridge, and reaches the generic PostgreSQL save path.
//
// It does not invoke or grant a plugin. The standard component is input-binding
// evidence only; capability, record Pattern, period, authorization, and persistence
// remain owned by their existing declarations and boundaries. This fixture uses
// the explicit ReferenceAuthorizer allow decision, not an authentication or
// authorization integration. The BoundItem-to-CommandInputBinding join below is
// test-local evidence, not a production adapter or a resolver/runtime contract.
//
// Opt-in against an empty disposable DB only; this test creates/drops
// public.tei_component_plan_orders and verifies the DB name before DDL.
//
//	CREATE DATABASE tei_command_pg_e2e;
//	TEI_COMMAND_STORE_PG_DSN='postgres://.../tei_command_pg_e2e?sslmode=disable' \
//	TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=tei_command_pg_e2e \
//	  go test ./cmd/tei -run '^TestStandardComponentBindingDrivesAPlanCommandAndPostgresReadback$' -v
func TestStandardComponentBindingDrivesAPlanCommandAndPostgresReadback(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing DDL without TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED=%s", databaseName)
	}

	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open isolated PostgreSQL: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("database confirmation failed: current_database=%q err=%v", actual, err)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.tei_component_plan_orders`); err != nil {
		t.Fatalf("reset disposable table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.tei_component_plan_orders`)
	})
	if _, err := db.ExecContext(ctx, `create table public.tei_component_plan_orders (
		order_id bigint primary key,
		customer_id bigint,
		status varchar(32) not null,
		order_date date not null
	)`); err != nil {
		t.Fatalf("create disposable table: %v", err)
	}

	root := standardComponentPlanWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load fixture workspace: %v", err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("fixture world failed semantic validation: %+v", diagnostics)
	}

	components, bindings := readStandardDeclarationsForTest(t, root)
	bindingReport, err := standardcomponent.Resolve(loaded.World, components, bindings)
	if err != nil {
		t.Fatalf("resolve standard component: %v", err)
	}
	resolved := functionFor(t, bindingReport, "order_entry", "sales.create_order")
	if resolved.Injection != "injected" || len(resolved.Inputs) != 3 {
		t.Fatalf("component input report=%+v, want three bound inputs", resolved)
	}

	// The component item name is not guessed to be the capability parameter
	// name. Join the read-only component report, the existing Application-owned
	// named CommandInputBinding, and the Capability's declared parameter types.
	patternID, commandBinding := commandBindingFor(t, loaded.World, "order_entry", "sales.create_order")
	if patternID != "order_entry.order_create" {
		t.Fatalf("command is supplied by pattern %s, want the existing record Pattern", patternID)
	}
	componentValues := map[string]string{"orderId": "0007", "status": "open", "orderDate": "2026-12-07"}
	inputs, err := componentInputsForCommand(
		resolved.Inputs,
		commandBinding.Inputs,
		capabilityInputsFor(t, loaded.World, "sales.create_order"),
		componentValues,
	)
	if err != nil {
		t.Fatalf("join component bindings to the authored command contract: %v", err)
	}
	wantInputs := map[string]string{"order_id": "0007", "status": "open", "order_date": "2026-12-07"}
	wantAttributes := map[string]core.CanonicalID{
		"order_id":   "sales.order.order_id",
		"status":     "sales.order.status",
		"order_date": "sales.order.order_date",
	}
	for _, input := range resolved.Inputs {
		parameter := parameterNameForAttribute(t, commandBinding.Inputs, input.Attribute)
		if wantAttributes[parameter] != input.Attribute {
			t.Fatalf("component item %q maps to %s, want %s", input.Item, input.Attribute, wantAttributes[parameter])
		}
		if got := inputs[parameter]; got != wantInputs[parameter] {
			t.Fatalf("mapped input %s=%q, want independent fixture value %q", parameter, got, wantInputs[parameter])
		}
	}
	if len(inputs) != len(wantInputs) {
		t.Fatalf("component-to-command inputs=%v, want exactly %v", inputs, wantInputs)
	}

	plan, ok := findPlan(loaded.World, "sales.create_order_plan")
	if !ok {
		t.Fatal("fixture has no sales.create_order_plan")
	}
	if len(plan.Operations) != 1 || plan.Operations[0] != "sales.create_order" || len(plan.Key) != 1 || plan.Key[0] != "sales.order.order_id" {
		t.Fatalf("fixture plan=%+v", plan)
	}
	// The run identity and the business write both obtain order_id from the
	// component projection, not a separately authored expected input map.
	keyValues, err := execution.KeyValuesFromInputs(plan, map[string]string{"order_id": inputs["order_id"]})
	if err != nil {
		t.Fatalf("derive run key from component value: %v", err)
	}

	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatalf("derive PostgreSQL mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatalf("build PostgreSQL store: %v", err)
	}
	executor := command.PostgresDataExecutor{World: loaded.World, Store: store}
	invoker := command.Invoker{
		World: loaded.World, Executor: executor, Authorizer: command.ReferenceAuthorizer{},
		// No UnitOfWork; PostgresDataExecutor owns the transaction.
		Periods:             openSalesMonthPeriod(),
		PersistenceObserver: command.PostgresPersistenceObserver{World: loaded.World, Store: store},
		DurableStore:        true,
		Recorder:            &command.MemoryRecorder{},
	}
	journal := &standardComponentPlanJournal{}
	digest, err := runPlanRevision(plan)
	if err != nil {
		t.Fatal(err)
	}
	decision, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan: plan, KeyValues: keyValues, Values: inputs,
		Commands: execution.NewPlanCommands(loaded.World, "order_entry"), Invoker: invoker,
		Journal: journal, Binding: runlog.Binding{PlanRevision: digest},
		World: loaded.World, Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("run plan through the existing command boundary: %v", err)
	}
	if decision.Action != runlog.Start || len(steps) != 1 || steps[0].Operation != "sales.create_order" || steps[0].Status != "resolved" {
		t.Fatalf("run decision=%+v steps=%+v", decision, steps)
	}
	if steps[0].Decision == nil || steps[0].Decision.EffectKind != "create" || steps[0].Decision.EffectData != "sales.order" || steps[0].Decision.Persistence != string(command.PersistenceResourceObserved) {
		t.Fatalf("step does not carry the declared and independently observed effect: %+v", steps[0])
	}
	if len(journal.records) == 0 || journal.records[len(journal.records)-1].Status != runlog.Completed {
		t.Fatalf("run journal did not record completion: %+v", journal.records)
	}
	// Independent read is the test's fixed expected outcome, not a value
	// derived from the executor response.
	var gotStatus, gotDate string
	if err := db.QueryRowContext(ctx, `select status, order_date::text from public.tei_component_plan_orders where order_id = 7`).Scan(&gotStatus, &gotDate); err != nil {
		t.Fatalf("independent readback: %v", err)
	}
	if gotStatus != "open" || gotDate != "2026-12-07" {
		t.Fatalf("stored row status=%q order_date=%q; expected open/2026-12-07", gotStatus, gotDate)
	}
}

// TestResolvedStandardComponentInputsReachExistingRunPlan checks the same
// resolver-to-Application-contract join without PostgreSQL. It uses the existing
// reference executor, so it proves typed command execution but not durable save.
func TestResolvedStandardComponentInputsReachExistingRunPlan(t *testing.T) {
	root := standardComponentPlanWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load fixture workspace: %v", err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("fixture world failed semantic validation: %+v", diagnostics)
	}
	report, err := standardcomponent.Resolve(loaded.World, loaded.StandardComponents, loaded.StandardBindings)
	if err != nil {
		t.Fatalf("resolve standard component: %v", err)
	}
	resolved := functionFor(t, report, "order_entry", "sales.create_order")
	if resolved.Injection != "injected" || len(resolved.Inputs) != 3 {
		t.Fatalf("component function=%+v, want injected with three inputs", resolved)
	}
	patternID, commandBinding := commandBindingFor(t, loaded.World, "order_entry", "sales.create_order")
	if patternID != "order_entry.order_create" {
		t.Fatalf("command is supplied by pattern %s, want the existing record Pattern", patternID)
	}
	values, err := componentInputsForCommand(
		resolved.Inputs,
		commandBinding.Inputs,
		capabilityInputsFor(t, loaded.World, "sales.create_order"),
		map[string]string{"orderId": "0007", "status": "open", "orderDate": "2026-12-07"},
	)
	if err != nil {
		t.Fatalf("join resolved component items to the explicit application command bindings: %v", err)
	}
	plan, ok := findPlan(loaded.World, "sales.create_order_plan")
	if !ok {
		t.Fatal("fixture has no sales.create_order_plan")
	}
	keyValues, err := execution.KeyValuesFromInputs(plan, map[string]string{"order_id": values["order_id"]})
	if err != nil {
		t.Fatalf("derive run key from component value: %v", err)
	}
	digest, err := runPlanRevision(plan)
	if err != nil {
		t.Fatalf("fingerprint plan declaration: %v", err)
	}
	journal := &standardComponentPlanJournal{}
	executor := &standardComponentCapturingExecutor{delegate: command.ReferenceExecutor{World: loaded.World}}
	invoker := command.Invoker{
		World: loaded.World, Executor: executor, Authorizer: command.ReferenceAuthorizer{},
		Periods: openSalesMonthPeriod(),
	}
	decision, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan: plan, KeyValues: keyValues, Values: values,
		Commands: execution.NewPlanCommands(loaded.World, "order_entry"), Invoker: invoker,
		Journal: journal, Binding: runlog.Binding{PlanRevision: digest},
		World: loaded.World, Preconditions: func(core.CanonicalID) string { return "" },
	})
	if err != nil {
		t.Fatalf("run plan through the existing command boundary: %v", err)
	}
	if decision.Action != runlog.Start || len(steps) != 1 || steps[0].Status != "resolved" {
		t.Fatalf("decision=%+v steps=%+v", decision, steps)
	}
	if steps[0].Decision == nil || steps[0].Decision.EffectKind != "create" || steps[0].Decision.EffectData != "sales.order" || steps[0].Decision.Persistence != string(command.PersistenceNotApplicable) {
		t.Fatalf("reference execution decision=%+v; it must not claim durable persistence", steps[0].Decision)
	}
	if len(executor.requests) != 1 {
		t.Fatalf("executor received %d command requests, want one", len(executor.requests))
	}
	request := executor.requests[0]
	if request.Application != "order_entry" || request.Pattern != "order_entry.order_create" || request.Capability != "sales.create_order" || len(request.Inputs) != len(values) {
		t.Fatalf("executed request=%+v, want existing record Pattern, capability, and exactly the component-joined inputs", request)
	}
	for name, want := range map[string]string{"order_id": "0007", "status": "open", "order_date": "2026-12-07"} {
		if request.Inputs[name] != want {
			t.Fatalf("request input %s=%q, want %q", name, request.Inputs[name], want)
		}
	}
	if len(journal.records) == 0 || journal.records[len(journal.records)-1].Status != runlog.Completed {
		t.Fatalf("run journal did not record completion: %+v", journal.records)
	}
}

type standardComponentCapturingExecutor struct {
	delegate command.Executor
	requests []command.Request
}

func (e *standardComponentCapturingExecutor) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	e.requests = append(e.requests, request)
	return e.delegate.Execute(ctx, request)
}

// Missing, duplicated, or mismatched item-to-parameter mappings are refusals
// before a request is assembled; neither names nor storage layout are guessed.
// The helper is a test-local bridge over existing declarations, not a production
// adapter or an extension of standardcomponent.Resolve.
func TestComponentInputsRequireACompleteUniqueCommandJoin(t *testing.T) {
	bound := []standardcomponent.BoundItem{
		{Item: "orderId", Attribute: "sales.order.order_id", Type: "std.identifier"},
		{Item: "status", Attribute: "sales.order.status", Type: "std.code"},
		{Item: "orderDate", Attribute: "sales.order.order_date", Type: "std.date"},
	}
	commandInputs := []application.CommandInputBinding{
		{Name: "order_id", Attribute: "sales.order.order_id"},
		{Name: "status", Attribute: "sales.order.status"},
		{Name: "order_date", Attribute: "sales.order.order_date"},
	}
	capabilityInputs := []semantic.Parameter{
		{Name: "order_id", Type: "std.identifier"},
		{Name: "status", Type: "std.code"},
		{Name: "order_date", Type: "std.date"},
	}
	componentValues := map[string]string{"orderId": "0007", "status": "open", "orderDate": "2026-12-07"}
	if _, err := componentInputsForCommand(bound, commandInputs, capabilityInputs, componentValues); err != nil {
		t.Fatalf("valid complete mapping was refused: %v", err)
	}
	for _, tc := range []struct {
		name    string
		bound   []standardcomponent.BoundItem
		command []application.CommandInputBinding
		want    string
	}{
		{name: "required component item missing", bound: bound[:2], command: commandInputs, want: "no component item supplies capability parameter order_date"},
		{name: "required parameter binding missing", bound: bound, command: commandInputs[:2], want: "no CommandInputBinding supplies required component item orderDate"},
		{name: "duplicate component canonical attribute", bound: append(append([]standardcomponent.BoundItem(nil), bound...), standardcomponent.BoundItem{Item: "dateAlias", Attribute: "sales.order.order_id", Type: "std.identifier"}), command: commandInputs, want: "more than one component item resolves to attribute sales.order.order_id"},
		{name: "duplicate command parameter", bound: bound, command: append(append([]application.CommandInputBinding(nil), commandInputs...), commandInputs[0]), want: "command parameter order_id is bound more than once"},
		{name: "duplicate command canonical attribute", bound: bound, command: []application.CommandInputBinding{{Name: "order_id", Attribute: "sales.order.order_id"}, {Name: "status", Attribute: "sales.order.order_id"}, commandInputs[2]}, want: "more than one command parameter binds attribute sales.order.order_id"},
		{name: "wrong attribute produces wrong parameter type", bound: bound, command: []application.CommandInputBinding{{Name: "order_id", Attribute: "sales.order.status"}, {Name: "status", Attribute: "sales.order.order_id"}, commandInputs[2]}, want: "component item status type std.code does not match capability parameter order_id type std.identifier"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := componentInputsForCommand(tc.bound, tc.command, capabilityInputs, componentValues)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error=%v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func componentInputsForCommand(
	bound []standardcomponent.BoundItem,
	commandInputs []application.CommandInputBinding,
	capabilityInputs []semantic.Parameter,
	valuesByItem map[string]string,
) (map[string]string, error) {
	itemsByAttribute := make(map[core.CanonicalID]standardcomponent.BoundItem, len(bound))
	itemsByName := make(map[string]standardcomponent.BoundItem, len(bound))
	for _, item := range bound {
		if item.Item == "" || item.Attribute == "" || item.Type == "" {
			return nil, fmt.Errorf("component item %q is not fully bound with attribute and type", item.Item)
		}
		if _, duplicate := itemsByName[item.Item]; duplicate {
			return nil, fmt.Errorf("component item %s appears more than once", item.Item)
		}
		if _, duplicate := itemsByAttribute[item.Attribute]; duplicate {
			return nil, fmt.Errorf("more than one component item resolves to attribute %s", item.Attribute)
		}
		itemsByName[item.Item] = item
		itemsByAttribute[item.Attribute] = item
	}

	parameterTypes := make(map[string]core.CanonicalID, len(capabilityInputs))
	parameterOrder := make([]string, 0, len(capabilityInputs))
	for _, parameter := range capabilityInputs {
		name := string(parameter.Name)
		if name == "" || parameter.Type == "" {
			return nil, fmt.Errorf("capability input must name both parameter and type")
		}
		if _, duplicate := parameterTypes[name]; duplicate {
			return nil, fmt.Errorf("capability parameter %s is declared more than once", name)
		}
		parameterTypes[name] = parameter.Type
		parameterOrder = append(parameterOrder, name)
	}

	parameterToItem := make(map[string]standardcomponent.BoundItem, len(commandInputs))
	attributeToParameter := make(map[core.CanonicalID]string, len(commandInputs))
	for _, binding := range commandInputs {
		name := string(binding.Name)
		if name == "" || binding.Attribute == "" {
			return nil, fmt.Errorf("CommandInputBinding must name both parameter and canonical attribute")
		}
		if _, declared := parameterTypes[name]; !declared {
			return nil, fmt.Errorf("CommandInputBinding names undeclared capability parameter %s", name)
		}
		if _, duplicate := parameterToItem[name]; duplicate {
			return nil, fmt.Errorf("command parameter %s is bound more than once", name)
		}
		if _, duplicate := attributeToParameter[binding.Attribute]; duplicate {
			return nil, fmt.Errorf("more than one command parameter binds attribute %s", binding.Attribute)
		}
		item, ok := itemsByAttribute[binding.Attribute]
		if !ok {
			return nil, fmt.Errorf("no component item supplies capability parameter %s at attribute %s", name, binding.Attribute)
		}
		if item.Type != parameterTypes[name] {
			return nil, fmt.Errorf("component item %s type %s does not match capability parameter %s type %s", item.Item, item.Type, name, parameterTypes[name])
		}
		parameterToItem[name] = item
		attributeToParameter[binding.Attribute] = name
	}
	for _, item := range bound {
		if _, ok := attributeToParameter[item.Attribute]; !ok {
			return nil, fmt.Errorf("no CommandInputBinding supplies required component item %s", item.Item)
		}
	}
	for _, name := range parameterOrder {
		if _, ok := parameterToItem[name]; !ok {
			return nil, fmt.Errorf("no component item supplies capability parameter %s", name)
		}
	}
	if len(valuesByItem) != len(itemsByName) {
		return nil, fmt.Errorf("fixture supplies %d component values for %d bound items", len(valuesByItem), len(itemsByName))
	}

	out := make(map[string]string, len(parameterToItem))
	for _, name := range parameterOrder {
		item := parameterToItem[name]
		value, ok := valuesByItem[item.Item]
		if !ok {
			return nil, fmt.Errorf("independent fixture has no value for component item %s", item.Item)
		}
		out[name] = value
	}
	return out, nil
}

func readStandardDeclarationsForTest(t *testing.T, root string) ([]standardcomponent.Component, []standardcomponent.Binding) {
	t.Helper()
	componentPath := filepath.Join(root, "standard-components", "order.tei")
	componentSource, err := os.ReadFile(componentPath)
	if err != nil {
		t.Fatalf("read test component source %s: %v", componentPath, err)
	}
	component, err := syntax.ParseStandardComponent(string(componentSource))
	if err != nil {
		t.Fatalf("parse test component source %s: %v", componentPath, err)
	}
	bindingPath := filepath.Join(root, "standard-bindings", "order-entry.tei")
	bindingSource, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatalf("read test binding source %s: %v", bindingPath, err)
	}
	binding, err := syntax.ParseStandardBinding(string(bindingSource))
	if err != nil {
		t.Fatalf("parse test binding source %s: %v", bindingPath, err)
	}
	return []standardcomponent.Component{component}, []standardcomponent.Binding{binding}
}

func capabilityInputsFor(t *testing.T, world ir.World, capabilityID core.CanonicalID) []semantic.Parameter {
	t.Helper()
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID == capabilityID {
				return append([]semantic.Parameter(nil), capability.Inputs...)
			}
		}
	}
	t.Fatalf("capability %s is not declared", capabilityID)
	return nil
}

func openSalesMonthPeriod() *command.MemoryPeriodState {
	state := command.NewMemoryPeriodState()
	state.SetScopeClosed("sales.month#1", false)
	return state
}

func parameterNameForAttribute(t *testing.T, bindings []application.CommandInputBinding, attribute core.CanonicalID) string {
	t.Helper()
	var found string
	for _, binding := range bindings {
		if binding.Attribute != attribute {
			continue
		}
		if found != "" {
			t.Fatalf("attribute %s has more than one command parameter", attribute)
		}
		found = string(binding.Name)
	}
	if found == "" {
		t.Fatalf("attribute %s has no command parameter binding", attribute)
	}
	return found
}

func commandBindingFor(t *testing.T, world ir.World, applicationID, capabilityID core.CanonicalID) (core.CanonicalID, *application.InteractionCommand) {
	t.Helper()
	for _, app := range world.Applications {
		if app.ID != applicationID {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Interaction == nil {
				continue
			}
			for i := range pattern.Interaction.Commands {
				if pattern.Interaction.Commands[i].Capability == capabilityID {
					return pattern.ID, &pattern.Interaction.Commands[i]
				}
			}
		}
	}
	t.Fatalf("application %s has no command mapping for %s", applicationID, capabilityID)
	return "", nil
}

func functionFor(t *testing.T, report standardcomponent.Report, applicationID, functionID string) standardcomponent.FunctionReport {
	t.Helper()
	for _, binding := range report.Applications {
		if binding.Application != core.CanonicalID(applicationID) || binding.Component != "tei.std.order_entry" {
			continue
		}
		for _, function := range binding.Functions {
			if string(function.ID) == functionID {
				return function
			}
		}
	}
	t.Fatalf("standard function %s for %s not found", functionID, applicationID)
	return standardcomponent.FunctionReport{}
}

func findPlan(world ir.World, id core.CanonicalID) (semantic.RunPlan, bool) {
	for _, namespace := range world.Semantics {
		for _, plan := range namespace.RunPlans {
			if plan.ID == id {
				return plan, true
			}
		}
	}
	return semantic.RunPlan{}, false
}

type standardComponentPlanJournal struct {
	records []runlog.Record
}

func (j *standardComponentPlanJournal) Append(record runlog.Record) error {
	j.records = append(j.records, record)
	return nil
}

func (j *standardComponentPlanJournal) Last(runKey string) (runlog.Record, bool, error) {
	for i := len(j.records) - 1; i >= 0; i-- {
		if j.records[i].RunKey == runKey {
			return j.records[i], true, nil
		}
	}
	return runlog.Record{}, false, nil
}

func standardComponentPlanWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "examples", "xtea-lowcode"), root)
	files := map[string]string{
		"standard-components/order.tei": `component tei.std.order_entry v1.0.0 {
    plugin tei.order.standard v1.0.0
    kind organization
    item-group order {
        item orderId type std.identifier required
        item status type std.code required
        item orderDate type std.date required
    }
    context application
    function sales.create_order {
        intent command
        input order
        output order
        capability sales.create_order
        context application
    }
}
`,
		"standard-bindings/order-entry.tei": `bind standard-component tei.std.order_entry v1.0.0 {
    application order_entry
    item order.orderId -> sales.order.order_id
    item order.status -> sales.order.status
    item order.orderDate -> sales.order.order_date
    context application "order_entry"
}
`,
		"semantic/sales/create-order-plan.tei": `namespace sales

run-plan sales.create_order_plan {
    operation sales.create_order
    key sales.order.order_id
    resume none
    output sales.order
    autonomy attended
}
`,
		"databases/sales-core/persistence/order.tei": `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.tei_component_plan_orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.customer_id -> customer_id storage int64 optional
    column sales.order.status -> status storage varchar required
    column sales.order.order_date -> order_date storage date required

    primary-key sales.order.order_id
}
`,
		"tei.workspace.yaml": "workspace: xtea_lowcode\nformatVersion: 1\nsources:\n  - semantic\n  - applications\n  - databases\n  - standard-components\n  - standard-bindings\n",
	}
	for path, content := range files {
		writeWorkspaceFile(t, root, path, content)
	}
	return root
}
