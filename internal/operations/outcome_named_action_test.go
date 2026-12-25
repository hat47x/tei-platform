package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// outcomeNamedActionWorld is the minimal synthetic example for two explicit
// state actions that share one update effect. The capability outcomes name
// different business results and the two command Patterns name different
// actions. The world is intentionally independent of every product workspace.
func outcomeNamedActionWorld() ir.World {
	world := surfaceTestWorld(database.AccessReadWrite, true)
	world.Semantics[0].Types = []semantic.Type{
		{ID: "std.code", Symbol: "code", Kind: semantic.TypePrimitive},
		{ID: "std.integer", Symbol: "integer", Kind: semantic.TypePrimitive},
		{ID: "std.boolean", Symbol: "boolean", Kind: semantic.TypePrimitive},
		{ID: "std.date", Symbol: "date", Kind: semantic.TypePrimitive},
		{ID: "std.text", Symbol: "text", Kind: semantic.TypePrimitive},
		{ID: "sales.order_status", Symbol: "orderStatus", Kind: semantic.TypeAlias, Underlying: "std.code", Values: []string{"F", "T"}},
	}
	for i := range world.Semantics[0].Data[0].Attributes {
		if world.Semantics[0].Data[0].Attributes[i].ID == "sales.order.status" {
			world.Semantics[0].Data[0].Attributes[i].TypeRef = "sales.order_status"
		}
	}
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{
			ID: "sales.order.payment_instruction_no", Symbol: "paymentInstructionNo", TypeRef: "std.code",
		})
	world.Semantics[0].Validations = []semantic.Validation{{
		ID: "sales.order.cancel_without_payment_instruction", Symbol: "cancelWithoutPaymentInstruction",
		Kind: semantic.ValidationOperator, Attribute: "sales.order.payment_instruction_no",
		Operator: "sales.line_is_absent",
	}}
	world.Semantics[0].Operators = []semantic.Operator{{
		ID: "sales.line_is_absent", Symbol: "lineIsAbsent",
		Input: semantic.OperatorInputPresence, InputName: "value",
		Inputs: []semantic.OperatorInputDeclaration{{Name: "value", Type: semantic.OperatorInputPresence}},
	}}
	world.Semantics[0].Capabilities = []semantic.Capability{
		{
			ID:       "sales.order.approve",
			Inputs:   []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output:   "sales.order",
			Outcomes: []semantic.Outcome{{Name: "approved", Payload: "sales.order"}},
			Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
		},
		{
			ID:       "sales.order.cancel",
			Inputs:   []semantic.Parameter{{Name: "order", Type: "sales.order"}},
			Output:   "sales.order",
			Outcomes: []semantic.Outcome{{Name: "cancelled", Payload: "sales.order"}},
			Effect:   &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
		},
	}
	return withPatterns(world,
		application.Pattern{
			ID: "order_entry.approve_order", Kind: application.PatternCommand,
			Capability: "sales.order.approve",
			Transition: &application.Transition{
				Attribute: "sales.order.status", From: "F", To: "T",
			},
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
				Capability: "sales.order.approve",
				Bindings: []application.InteractionBinding{{
					Entry: "http-api", Route: "/orders/approve", Method: "post", BodyFormat: "json",
				}},
			}}},
		},
		application.Pattern{
			ID: "order_entry.cancel_order", Kind: application.PatternCommand,
			Capability: "sales.order.cancel",
			Transition: &application.Transition{
				Attribute: "sales.order.status", From: "T", To: "F",
				Requires: []core.CanonicalID{"sales.order.cancel_without_payment_instruction"},
			},
			Interaction: &application.Interaction{Commands: []application.InteractionCommand{{
				Capability: "sales.order.cancel",
				Bindings: []application.InteractionBinding{{
					Entry: "http-api", Route: "/orders/cancel", Method: "post", BodyFormat: "json",
				}},
			}}},
		},
	)
}

// TestOutcomeNamedActionsKeepSeparateIDsAndSharedEffect is the hand-written
// expected for the minimal example. Two explicit state actions are not two
// claims on the one derived update: each command Pattern keeps its own
// operation id and capability binding, and both carry the same update effect.
func TestOutcomeNamedActionsKeepSeparateIDsAndSharedEffect(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	surface := DeriveOperationSurface(world, "order_entry")

	if len(surface.Conflicts) != 0 {
		t.Fatalf("two named actions sharing an update effect must not conflict: %+v", surface.Conflicts)
	}
	if generic, ok := findOperation(surface, "order_entry.update.sales.order"); !ok ||
		generic.Origin != "derived" {
		t.Fatalf("the standard update must remain alongside named actions: %+v", surface.Operations)
	}

	for _, id := range []string{"order_entry.approve_order", "order_entry.cancel_order"} {
		operation, ok := findOperation(surface, id)
		if !ok {
			t.Fatalf("named action operation %s is missing: %+v", id, surface.Operations)
		}
		if operation.Kind != "update" || operation.Target != "sales.order" ||
			operation.Origin != "derived" || operation.OverriddenBy != "" {
			t.Fatalf("named action must keep its own update operation identity: %+v", operation)
		}
		if len(operation.Effects) != 1 || operation.Effects[0] != "update:sales.order" {
			t.Fatalf("named action must carry the shared update effect: %+v", operation)
		}
		if operation.Concurrency != "expected-state" {
			t.Fatalf("named action must keep the update's expected-state concurrency: %+v", operation)
		}
		if operation.Transition == nil || operation.Transition.Attribute != "sales.order.status" ||
			operation.Transition.From == "" || operation.Transition.To == "" {
			t.Fatalf("named action must carry its declared source and fixed target state: %+v", operation)
		}
		if operation.Basis != "declared:"+id {
			t.Fatalf("named action must retain its declaration basis: %+v", operation)
		}
	}

	approve, _ := findOperation(surface, "order_entry.approve_order")
	cancel, _ := findOperation(surface, "order_entry.cancel_order")
	if approve.Binding != "sales.order.approve" || cancel.Binding != "sales.order.cancel" {
		t.Fatalf("named actions must retain different capability bindings: approve=%+v cancel=%+v", approve, cancel)
	}
	if approve.ID == cancel.ID {
		t.Fatal("two named actions must not collapse into one operation id")
	}
	if approve.Transition.From != "F" || approve.Transition.To != "T" || len(approve.Transition.Requires) != 0 {
		t.Fatalf("approval must declare F -> T with no additional rule: %+v", approve.Transition)
	}
	if cancel.Transition.From != "T" || cancel.Transition.To != "F" ||
		len(cancel.Transition.Requires) != 1 ||
		cancel.Transition.Requires[0] != "sales.order.cancel_without_payment_instruction" {
		t.Fatalf("cancellation must declare T -> F and its payment-instruction guard: %+v", cancel.Transition)
	}
	if !containsString(cancel.Preconditions, "sales.order.cancel_without_payment_instruction") ||
		containsString(approve.Preconditions, "sales.order.cancel_without_payment_instruction") {
		t.Fatalf("only cancellation must carry the extra validation precondition: approve=%v cancel=%v",
			approve.Preconditions, cancel.Preconditions)
	}
	for id, outcome := range map[string]string{
		"order_entry.approve_order": "approved",
		"order_entry.cancel_order":  "cancelled",
	} {
		contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("named action %s must keep an operation contract: %v", id, err)
		}
		if contract.Kind != "update" || contract.Binding == "" || contract.Operation != id {
			t.Fatalf("named action %s contract lost its identity: %+v", id, contract)
		}
		if contract.Transition == nil || contract.Transition.Attribute != "sales.order.status" {
			t.Fatalf("named action %s contract lost its transition: %+v", id, contract.Transition)
		}
		if len(contract.Outcomes) != 1 || contract.Outcomes[0].Name != core.LocalName(outcome) {
			t.Fatalf("named action %s contract lost its outcome %s: %+v", id, outcome, contract.Outcomes)
		}
		hasGuard := false
		for _, rule := range contract.Rules {
			if rule.ID == "sales.order.cancel_without_payment_instruction" {
				hasGuard = true
			}
		}
		if hasGuard != (id == "order_entry.cancel_order") {
			t.Fatalf("named action %s guard rules = %+v", id, contract.Rules)
		}
		api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("named action %s must keep its operation API: %v", id, err)
		}
		if api.XTeiOperation.Kind != "update" || api.XTeiOperation.Binding == "" {
			t.Fatalf("named action %s API lost its kind or binding: %+v", id, api.XTeiOperation)
		}
		if api.XTeiOperation.Transition == nil || api.XTeiOperation.Transition.To == "" {
			t.Fatalf("named action %s API lost its fixed transition target: %+v", id, api.XTeiOperation)
		}
	}

	missing := 0
	for _, gap := range surface.Gaps {
		if gap.Target == "sales.order" && gap.Kind == "update" &&
			strings.Contains(gap.Detail, "no transition precondition contract") {
			missing++
		}
	}
	if missing != 0 {
		t.Fatalf("a fully declared transition must not be reported as missing its precondition: %+v", surface.Gaps)
	}
}

// TestNamedActionsWithoutTransitionStopBeforeContract fixes the safe stop:
// named outcome-bearing actions still keep their operation ids, but without a
// declared transition clause they get no standard operation contract and the
// surface states the missing declaration. No outcome name is read as a state.
func TestNamedActionsWithoutTransitionStopBeforeContract(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	for i := range world.Applications[0].Patterns {
		world.Applications[0].Patterns[i].Transition = nil
	}
	surface := DeriveOperationSurface(world, "order_entry")
	for _, id := range []string{"order_entry.approve_order", "order_entry.cancel_order"} {
		operation, ok := findOperation(surface, id)
		if !ok || operation.Transition != nil {
			t.Fatalf("named action %s must stay visible without an invented transition: %+v", id, operation)
		}
		if _, err := BuildOperationContract(world, "order_entry", core.CanonicalID(id)); err == nil ||
			!strings.Contains(err.Error(), "no valid transition declaration") {
			t.Fatalf("named action %s without transition must receive no standard contract: %v", id, err)
		}
		if _, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(id)); err == nil {
			t.Fatalf("named action %s without transition must receive no operation API", id)
		}
		if _, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID(id)); err == nil {
			t.Fatalf("named action %s without transition must not reach the declared update path", id)
		}
	}
	found := 0
	for _, gap := range surface.Gaps {
		if strings.Contains(gap.Detail, "no transition clause") {
			found++
		}
	}
	if found != 2 {
		t.Fatalf("both undeclared named actions must be stated as gaps: %+v", surface.Gaps)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// outcomeNamedActionOperationWorld adds the declarations the existing declared
// update path already asks for: one record Pattern whose commands run the two
// capabilities, and a Database Contract that permits the status attribute to
// be written. It is the same synthetic action example, not a product fixture.
func outcomeNamedActionOperationWorld() ir.World {
	world := outcomeNamedActionWorld()
	world.Databases = []database.Database{{
		ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere,
		Contracts: []database.Contract{{
			ID: "sales_core.order", Version: database.ContractVersion{Major: 1, Minor: 0},
			Reads: []core.CanonicalID{"sales.order"}, Writes: []core.CanonicalID{"sales.order.status"},
		}},
	}}
	world.Applications[0].Databases[0].RequiredContracts = []database.ContractRequirement{
		{ContractID: "sales_core.order", CompatibleMajor: 1},
	}
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.order_actions", Kind: application.PatternRecord, Data: "sales.order",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{
			{Capability: "sales.order.approve"},
			{Capability: "sales.order.cancel"},
		}},
	})
	return world
}

// TestOutcomeNamedActionsReachTheExistingDeclaredUpdatePath fixes that the new
// operation ids are not a new operation API: the existing declared-update
// derivation can select both named actions when the record Pattern and write
// declaration the existing path already requires are present.
func TestOutcomeNamedActionsReachTheExistingDeclaredUpdatePath(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	for id, want := range map[string]struct {
		route      string
		capability string
		from       string
		to         string
	}{
		"order_entry.approve_order": {route: "/orders/approve", capability: "sales.order.approve", from: "F", to: "T"},
		"order_entry.cancel_order":  {route: "/orders/cancel", capability: "sales.order.cancel", from: "T", to: "F"},
	} {
		update, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("the existing declared-update path must accept named action %s: %v", id, err)
		}
		if update.Operation != id || update.Capability != want.capability {
			t.Fatalf("named action %s selected the wrong update: %+v", id, update)
		}
		if update.Route != want.route {
			t.Fatalf("named action %s route = %q, want %q", id, update.Route, want.route)
		}
		if update.Transition == nil || update.Transition.From != want.from || update.Transition.To != want.to {
			t.Fatalf("named action %s lost its declared transition: %+v", id, update.Transition)
		}
		if got := len(update.Transition.Requires); got != map[string]int{"order_entry.approve_order": 0, "order_entry.cancel_order": 1}[id] {
			t.Fatalf("named action %s transition requires=%v", id, update.Transition.Requires)
		}
		if update.Pattern != "order_entry.order_actions" {
			t.Fatalf("named action %s pattern = %q, want the shared record action pattern", id, update.Pattern)
		}
	}
}

// TestTransitionExposesStateAsServerFixedNotClientMutable pins the boundary:
// the transition state remains in the update write scope, but it is a
// server-fixed input rather than a request property, DeclaredUpdate.Mutable
// entry, or nullable free caller value. A state-only transition still derives.
func TestTransitionExposesStateAsServerFixedNotClientMutable(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	for id, want := range map[string]string{
		"order_entry.approve_order": "T",
		"order_entry.cancel_order":  "F",
	} {
		contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("contract %s: %v", id, err)
		}
		if len(contract.FixedInputs) != 1 ||
			contract.FixedInputs[0].Name != "status" ||
			contract.FixedInputs[0].Attribute != "sales.order.status" ||
			contract.FixedInputs[0].Value != want {
			t.Fatalf("contract %s fixed inputs=%+v", id, contract.FixedInputs)
		}
		if !hasCanonicalAttribute(contract.UpdateScope, "sales.order.status") {
			t.Fatalf("contract %s must keep the fixed state in the declared write scope: %+v", id, contract.UpdateScope)
		}

		api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("API %s: %v", id, err)
		}
		if len(api.XTeiOperation.FixedInputs) != 1 ||
			api.XTeiOperation.FixedInputs[0].Name != "status" ||
			api.XTeiOperation.FixedInputs[0].Attribute != "sales.order.status" ||
			api.XTeiOperation.FixedInputs[0].Value != want {
			t.Fatalf("API %s fixed inputs=%+v", id, api.XTeiOperation.FixedInputs)
		}
		properties := schemaProperties(t, api, id+"Input")
		if _, offered := properties["status"]; offered {
			t.Fatalf("API %s offered the server-fixed state as a client property: %#v", id, properties)
		}
		object := schemaObject(t, api, id+"Input")
		if required, ok := object["required"].([]string); ok {
			if containsString(required, "status") {
				t.Fatalf("API %s required the caller to supply the server-fixed state: %v", id, required)
			}
		}

		update, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("state-only declared update %s: %v", id, err)
		}
		if len(update.Mutable) != 0 {
			t.Fatalf("transition-only update %s must expose no client-mutable input: %+v", id, update.Mutable)
		}
		if len(update.FixedInputs) != 1 ||
			update.FixedInputs[0].Name != "status" ||
			update.FixedInputs[0].Attribute != "sales.order.status" ||
			update.FixedInputs[0].Value != want {
			t.Fatalf("declared update %s fixed inputs=%+v", id, update.FixedInputs)
		}
	}

	// The ordinary derived update is neither removed nor fixed: its mutable
	// state property and ordinary UpdateScope stay exactly as before.
	generic, err := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("generic update API: %v", err)
	}
	if len(generic.XTeiOperation.FixedInputs) != 0 {
		t.Fatalf("ordinary update acquired server-fixed inputs: %+v", generic.XTeiOperation.FixedInputs)
	}
	if _, ok := schemaProperties(t, generic, "order_entry.update.sales.orderInput")["status"]; !ok {
		t.Fatal("ordinary update lost its caller-mutable status property")
	}
}

func hasCanonicalAttribute(scope *UpdateScope, want core.CanonicalID) bool {
	if scope == nil || !scope.Derived {
		return false
	}
	for _, attribute := range scope.Attributes {
		if attribute == want {
			return true
		}
	}
	return false
}

func TestTransitionGuardExposesExistingSingleRowReads(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	contract, err := BuildOperationContract(world, "order_entry", "order_entry.cancel_order")
	if err != nil {
		t.Fatalf("cancel contract: %v", err)
	}
	if len(contract.TransitionGuards) != 1 {
		t.Fatalf("cancel transition guards=%+v", contract.TransitionGuards)
	}
	guard := contract.TransitionGuards[0]
	if guard.Rule != "sales.order.cancel_without_payment_instruction" ||
		guard.Kind != semantic.ValidationOperator ||
		guard.Operator != "sales.line_is_absent" {
		t.Fatalf("guard lost its existing Validation/Operator identity: %+v", guard)
	}
	if len(guard.Inputs) != 1 ||
		guard.Inputs[0].Name != "value" ||
		guard.Inputs[0].Type != semantic.OperatorInputPresence ||
		guard.Inputs[0].Attribute != "sales.order.payment_instruction_no" ||
		guard.Inputs[0].OfEachRow ||
		guard.Inputs[0].IsLiteral {
		t.Fatalf("guard direct reads=%+v", guard.Inputs)
	}
	if len(contract.TransitionGuardReads) != 1 ||
		contract.TransitionGuardReads[0] != "sales.order.payment_instruction_no" {
		t.Fatalf("guards' stored read union=%v", contract.TransitionGuardReads)
	}
	api, err := BuildOperationAPI(world, "order_entry", "order_entry.cancel_order")
	if err != nil {
		t.Fatalf("cancel API: %v", err)
	}
	if len(api.XTeiOperation.TransitionGuards) != 1 ||
		len(api.XTeiOperation.TransitionGuardReads) != 1 ||
		api.XTeiOperation.TransitionGuardReads[0] != "sales.order.payment_instruction_no" {
		t.Fatalf("API lost the guard reads: %+v", api.XTeiOperation)
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.cancel_order")
	if err != nil {
		t.Fatalf("cancel declared update: %v", err)
	}
	if len(update.TransitionGuards) != 1 ||
		len(update.TransitionGuardReads) != 1 ||
		update.TransitionGuardReads[0] != "sales.order.payment_instruction_no" {
		t.Fatalf("DeclaredUpdate lost the guard reads: %+v", update)
	}

	approve, err := BuildOperationContract(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("approve contract: %v", err)
	}
	if len(approve.TransitionGuards) != 0 || len(approve.TransitionGuardReads) != 0 {
		t.Fatalf("approval has no Requires and must have no guard reads: %+v", approve)
	}
}

func TestRelationAndRowScopedTransitionGuardsStopBeforeContract(t *testing.T) {
	for name, add := range map[string]func(*ir.World){
		"relation-unique": func(world *ir.World) {
			world.Semantics[0].Validations = append(world.Semantics[0].Validations, semantic.Validation{
				ID: "sales.order.cancel_relation_guard", Symbol: "cancelRelationGuard",
				Kind: semantic.ValidationRelationUnique, Attribute: "sales.order.status",
				Relation: "sales.order.guard_lines",
			})
			setTransitionRequires(world, "order_entry.cancel_order", "sales.order.cancel_relation_guard")
		},
		"row-scoped operator": func(world *ir.World) {
			world.Semantics[0].Operators = append(world.Semantics[0].Operators, semantic.Operator{
				ID: "sales.line_is_absent_rows", Symbol: "lineIsAbsentRows",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{{
					Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true,
				}},
			})
			world.Semantics[0].Validations = append(world.Semantics[0].Validations, semantic.Validation{
				ID: "sales.order.cancel_rows_guard", Symbol: "cancelRowsGuard",
				Kind: semantic.ValidationOperator, Attribute: "sales.order.payment_instruction_no",
				Operator: "sales.line_is_absent_rows",
			})
			setTransitionRequires(world, "order_entry.cancel_order", "sales.order.cancel_rows_guard")
		},
	} {
		t.Run(name, func(t *testing.T) {
			world := outcomeNamedActionWorld()
			add(&world)
			surface := DeriveOperationSurface(world, "order_entry")
			found := false
			for _, gap := range surface.Gaps {
				if gap.Target == "sales.order" && gap.Kind == "update" &&
					strings.Contains(gap.Detail, "no transition precondition contract") &&
					strings.Contains(gap.Detail, "not one stored row") {
					found = true
				}
			}
			if !found {
				t.Fatalf("a guard that is not single-row must be a gap: %+v", surface.Gaps)
			}
			if _, err := BuildOperationContract(world, "order_entry", "order_entry.cancel_order"); err == nil {
				t.Fatal("a relation or row-scoped guard must not receive a standard contract")
			}
		})
	}
}

func setTransitionRequires(world *ir.World, patternID string, validationID string) {
	for i := range world.Applications[0].Patterns {
		if string(world.Applications[0].Patterns[i].ID) == patternID {
			world.Applications[0].Patterns[i].Transition.Requires = []core.CanonicalID{core.CanonicalID(validationID)}
			return
		}
	}
	panic("test world has no pattern " + patternID)
}

func TestTransitionGuardRowsUseExistingPresenceSemantics(t *testing.T) {
	world := outcomeNamedActionWorld()
	var validation semantic.Validation
	for _, candidate := range world.Semantics[0].Validations {
		if candidate.ID == "sales.order.cancel_without_payment_instruction" {
			validation = candidate
			break
		}
	}
	if validation.ID == "" {
		t.Fatal("test world has no cancel guard validation")
	}
	attribute := core.CanonicalID("sales.order.payment_instruction_no")
	rows := []driver.ContractQueryRow{
		{Attributes: map[core.CanonicalID]any{attribute: nil}},
		{Attributes: map[core.CanonicalID]any{attribute: ""}},
		{Attributes: map[core.CanonicalID]any{attribute: "PI-100"}},
		{Attributes: map[core.CanonicalID]any{attribute: 42}},
		{Attributes: map[core.CanonicalID]any{}},
	}
	relation := semantic.Relation{
		ID: "sales.order.guard_rows", Symbol: "guardRows",
		Target: "sales.order", Cardinality: semantic.CardinalityOne,
	}
	detail, err := validationread.NewDetail(
		world.Semantics, relation, world.Semantics[0].Data[0], rows, validationeval.CoverageComplete)
	if err != nil {
		t.Fatalf("build independent synthetic guard rows: %v", err)
	}
	implementations, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{
			Operator: "sales.line_is_absent", Implementation: "tei.presence.is-absent",
		}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("resolve the existing presence implementation: %v", err)
	}
	operators := validationeval.Operators{
		Declared:        []semantic.Operator{world.Semantics[0].Operators[0]},
		Implementations: implementations,
	}
	decisions, err := detail.Decide(validation, operators)
	if err != nil {
		t.Fatalf("decide the presence guard from existing rows: %v", err)
	}
	want := []string{"satisfied", "not-satisfied", "not-satisfied", "not-satisfied"}
	if len(decisions.Rows) != len(want)+1 {
		t.Fatalf("row decisions=%d, want %d", len(decisions.Rows), len(want)+1)
	}
	for i, expected := range want {
		if decisions.Rows[i].Result != validationeval.Result(expected) {
			t.Fatalf("row %d result=%q, want %q (decisions=%+v)", i, decisions.Rows[i].Result, expected, decisions)
		}
	}
	if last := decisions.Rows[len(want)]; last.Result != "" ||
		last.Undecided == nil ||
		last.Undecided.Reason != validationeval.UndecidedValueNotFetched ||
		last.Undecided.Attribute != attribute {
		t.Fatalf("an unfetched guard attribute must stay undecided: %+v", last)
	}
}

// outcomeNamedActionMixedWorld adds a second, client-changeable attribute to
// the transition fixture. The state stays server-fixed while the client still
// supplies the other writable input; the two sets must not collapse.
func outcomeNamedActionMixedWorld() ir.World {
	world := outcomeNamedActionOperationWorld()
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.memo", Symbol: "memo", TypeRef: "std.text"})
	world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: "sales.order.memo", Column: "memo",
		Storage: persistence.StorageVarchar, Nullability: persistence.Optional,
	})
	world.Databases[0].Contracts[0].Writes = append(world.Databases[0].Contracts[0].Writes, "sales.order.memo")
	return world
}

func TestTransitionKeepsClientMutableInputsSeparateFromFixedState(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	api, err := BuildOperationAPI(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("mixed transition API: %v", err)
	}
	properties := schemaProperties(t, api, "order_entry.approve_orderInput")
	if _, offered := properties["status"]; offered {
		t.Fatalf("mixed transition offered the server-fixed state: %#v", properties)
	}
	if _, offered := properties["memo"]; !offered {
		t.Fatalf("mixed transition lost the client-mutable memo property: %#v", properties)
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("mixed transition declared update: %v", err)
	}
	if len(update.Mutable) != 1 || update.Mutable["memo"] != "sales.order.memo" {
		t.Fatalf("mixed transition client-mutable inputs=%+v", update.Mutable)
	}
	if len(update.FixedInputs) != 1 || update.FixedInputs[0].Attribute != "sales.order.status" {
		t.Fatalf("mixed transition server-fixed inputs=%+v", update.FixedInputs)
	}
	if _, collision := update.Mutable["status"]; collision {
		t.Fatalf("server-fixed state leaked into client Mutable: %+v", update.Mutable)
	}
}

func outcomeNamedActionVersionedWorld() ir.World {
	world := outcomeNamedActionOperationWorld()
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes,
		semantic.Attribute{ID: "sales.order.row_version", Symbol: "rowVersion", TypeRef: "std.integer", Required: true})
	world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: "sales.order.row_version", Column: "row_version",
		Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	world.Persistence[0].VersionAttribute = "sales.order.row_version"
	return world
}

// TestUpdateAPIProjectsRequiredReservedFieldsForNormalAndTransition pins the
// reserved read-value fields in the same closed request schema as the key and
// mutable inputs. The generated entry requires expected for an ordinary update
// and expectedVersion whenever a version is declared; a transition may omit
// expected because its state is server-fixed, but it still requires the version
// when versioned. The fixed state is never a property or an expected-map key.
func TestUpdateAPIProjectsRequiredReservedFieldsForNormalAndTransition(t *testing.T) {
	world := outcomeNamedActionVersionedWorld()
	for _, id := range []string{
		"order_entry.update.sales.order",
		"order_entry.approve_order",
		"order_entry.cancel_order",
	} {
		api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("API %s: %v", id, err)
		}
		properties := schemaProperties(t, api, id+"Input")
		expected, ok := properties["expected"].(map[string]any)
		if !ok || expected["type"] != "object" || expected["additionalProperties"] != false {
			t.Fatalf("API %s expected schema=%#v", id, properties["expected"])
		}
		expectedProperties, ok := expected["properties"].(map[string]any)
		if !ok {
			t.Fatalf("API %s expected properties=%#v", id, expected["properties"])
		}
		required, _ := schemaObject(t, api, id+"Input")["required"].([]string)
		isTransition := id != "order_entry.update.sales.order"
		if containsString(required, "expected") == isTransition {
			t.Fatalf("API %s required=%v, expected is required only for the ordinary update", id, required)
		}
		if _, ok := expectedProperties["status"]; ok == isTransition {
			t.Fatalf("API %s expected keys=%v, status must be a mutable key only for the ordinary update", id, expectedProperties)
		}
		version, ok := properties["expectedVersion"].(map[string]any)
		if !ok || version["type"] != "string" {
			t.Fatalf("API %s expectedVersion schema=%#v", id, properties["expectedVersion"])
		}
		if !containsString(required, "expectedVersion") {
			t.Fatalf("API %s required=%v, the versioned operation requires expectedVersion", id, required)
		}
	}

	nonVersioned := outcomeNamedActionOperationWorld()
	api, err := BuildOperationAPI(nonVersioned, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("non-versioned API: %v", err)
	}
	if _, exists := schemaProperties(t, api, "order_entry.update.sales.orderInput")["expectedVersion"]; exists {
		t.Fatal("a non-versioned update must not publish expectedVersion")
	}

	for _, id := range []string{"order_entry.approve_order", "order_entry.cancel_order"} {
		update, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("derived update %s: %v", id, err)
		}
		if !update.Versioned || len(update.Mutable) != 0 || len(update.FixedInputs) != 1 {
			t.Fatalf("derived update %s=%+v, reserved fields must not become Mutable", id, update)
		}
		for _, reserved := range []string{"expected", "expectedVersion"} {
			if _, writable := update.Mutable[reserved]; writable {
				t.Fatalf("derived update %s misread reserved field %s as writable: %+v", id, reserved, update.Mutable)
			}
		}
	}
	generic, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary derived update: %v", err)
	}
	if !generic.Versioned || len(generic.FixedInputs) != 0 ||
		generic.Mutable["status"] != "sales.order.status" {
		t.Fatalf("ordinary derived update=%+v, want mutable status and no fixed inputs", generic)
	}
	for _, reserved := range []string{"expected", "expectedVersion"} {
		if _, writable := generic.Mutable[reserved]; writable {
			t.Fatalf("ordinary update misread reserved field %s as writable: %+v", reserved, generic.Mutable)
		}
	}
}

func TestNamedActionsWithUnresolvedTransitionStopBeforeContract(t *testing.T) {
	for name, mutate := range map[string]func(*application.Pattern){
		"unknown state attribute": func(pattern *application.Pattern) {
			pattern.Transition.Attribute = "sales.order.missing_state"
		},
		"unknown guard validation": func(pattern *application.Pattern) {
			pattern.Transition.Requires = []core.CanonicalID{"sales.order.missing_guard"}
		},
		"guard on another data": func(pattern *application.Pattern) {
			pattern.Transition.Requires = []core.CanonicalID{"sales.other.rule"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			world := outcomeNamedActionWorld()
			mutate(&world.Applications[0].Patterns[0])
			if name == "guard on another data" {
				world.Semantics[0].Validations = append(world.Semantics[0].Validations, semantic.Validation{
					ID: "sales.other.rule", Kind: semantic.ValidationPositive, Attribute: "sales.other.status",
				})
				world.Semantics[0].Data = append(world.Semantics[0].Data, semantic.Data{
					ID: "sales.other", Attributes: []semantic.Attribute{{ID: "sales.other.status", TypeRef: "std.code"}},
				})
			}
			surface := DeriveOperationSurface(world, "order_entry")
			if _, ok := findOperation(surface, "order_entry.approve_order"); !ok {
				t.Fatalf("the incomplete named action must still be visible: %+v", surface.Operations)
			}
			missing := false
			for _, gap := range surface.Gaps {
				if gap.Target == "sales.order" && gap.Kind == "update" &&
					strings.Contains(gap.Detail, "no transition precondition contract") {
					missing = true
				}
			}
			if !missing {
				t.Fatalf("the unresolved transition must be a gap: %+v", surface.Gaps)
			}
			if _, err := BuildOperationContract(world, "order_entry", "order_entry.approve_order"); err == nil {
				t.Fatal("an unresolved transition must not receive a standard contract")
			}
		})
	}
}

func TestNamedActionsWithUnknownGuardOperatorStopBeforeContract(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	world.Semantics[0].Operators = nil
	surface := DeriveOperationSurface(world, "order_entry")
	found := false
	for _, gap := range surface.Gaps {
		if gap.Target == "sales.order" && gap.Kind == "update" &&
			strings.Contains(gap.Detail, "operator sales.line_is_absent is not declared") &&
			strings.Contains(gap.Detail, "no transition precondition contract") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the unresolved guard operator must be stated as a gap: %+v", surface.Gaps)
	}
	if _, err := BuildOperationContract(world, "order_entry", "order_entry.cancel_order"); err == nil {
		t.Fatal("an unresolved guard operator must not receive a standard contract")
	}
	if _, err := BuildOperationAPI(world, "order_entry", "order_entry.cancel_order"); err == nil {
		t.Fatal("an unresolved guard operator must not receive an operation API")
	}
	if _, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.cancel_order"); err == nil {
		t.Fatal("an unresolved guard operator must not reach the declared update path")
	}
}

// TestTransitionStateValuesRespectDeclaredDomainAndType adds the negative
// counterparts to the F -> T / T -> F positive example: a literal outside the
// type's declared Values, and a literal of the wrong primitive type, both stop
// before an operation contract or the existing declared-update path exists.
func TestTransitionStateValuesRespectDeclaredDomainAndType(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(ir.World)
		want   string
	}{
		"source outside declared domain": {
			mutate: func(world ir.World) {
				world.Applications[0].Patterns[0].Transition.From = "PENDING"
			},
			want: "outside the declared value domain",
		},
		"fixed target outside declared domain": {
			mutate: func(world ir.World) {
				world.Applications[0].Patterns[0].Transition.To = "PENDING"
			},
			want: "outside the declared value domain",
		},
		"source type mismatch": {
			mutate: func(world ir.World) {
				stateAttribute(&world).TypeRef = "std.integer"
			},
			want: "not an integer",
		},
		"fixed target type mismatch": {
			mutate: func(world ir.World) {
				stateAttribute(&world).TypeRef = "std.integer"
				world.Applications[0].Patterns[0].Transition.From = "1"
			},
			want: "fixed target state",
		},
	} {
		t.Run(name, func(t *testing.T) {
			world := outcomeNamedActionOperationWorld()
			tc.mutate(world)
			surface := DeriveOperationSurface(world, "order_entry")
			approved, ok := findOperation(surface, "order_entry.approve_order")
			if !ok || approved.Transition != nil {
				t.Fatalf("an invalid state value must not produce a transition contract: %+v", approved)
			}
			found := false
			for _, gap := range surface.Gaps {
				if gap.Target == "sales.order" && gap.Kind == "update" &&
					strings.Contains(gap.Detail, tc.want) &&
					strings.Contains(gap.Detail, "no transition precondition contract") {
					found = true
				}
			}
			if !found {
				t.Fatalf("the rejected state value must be stated as a gap: %+v", surface.Gaps)
			}
			for label, call := range map[string]func() error{
				"operation contract": func() error {
					_, err := BuildOperationContract(world, "order_entry", "order_entry.approve_order")
					return err
				},
				"operation API": func() error {
					_, err := BuildOperationAPI(world, "order_entry", "order_entry.approve_order")
					return err
				},
				"declared update": func() error {
					_, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.approve_order")
					return err
				},
			} {
				if err := call(); err == nil {
					t.Fatalf("%s accepted a transition with an invalid state value", label)
				}
			}
		})
	}
}

func stateAttribute(world *ir.World) *semantic.Attribute {
	for i := range world.Semantics[0].Data[0].Attributes {
		if world.Semantics[0].Data[0].Attributes[i].ID == "sales.order.status" {
			return &world.Semantics[0].Data[0].Attributes[i]
		}
	}
	panic("test world has no sales.order.status attribute")
}
