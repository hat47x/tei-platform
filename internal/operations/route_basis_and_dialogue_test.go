package operations

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// routeBasisSharedCapabilityWorld makes the two named operations run the same
// capability while keeping their different command Patterns and declared
// routes. The operation id and route must still belong to each Pattern.
func routeBasisSharedCapabilityWorld() ir.World {
	world := outcomeNamedActionMixedWorld()
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.cancel_order" {
			continue
		}
		pattern.Capability = "sales.order.approve"
		if pattern.Interaction != nil {
			for j := range pattern.Interaction.Commands {
				pattern.Interaction.Commands[j].Capability = "sales.order.approve"
			}
		}
	}
	return world
}

// routeBasisOtherApplicationWorld prepends another application declaring the
// same capability on its own route. It must not replace order_entry's route.
func routeBasisOtherApplicationWorld() ir.World {
	world := outcomeNamedActionMixedWorld()
	other := world.Applications[0]
	other.ID = "aaa_intake"
	other.Patterns = nil
	for _, pattern := range world.Applications[0].Patterns {
		if pattern.ID != "order_entry.approve_order" {
			continue
		}
		copied := pattern
		interaction := *pattern.Interaction
		interaction.Commands = append([]application.InteractionCommand(nil), interaction.Commands...)
		bindings := append([]application.InteractionBinding(nil), interaction.Commands[0].Bindings...)
		bindings[0].Route = "/intake/approve"
		interaction.Commands[0].Bindings = bindings
		copied.ID = "aaa_intake.approve_order"
		copied.Interaction = &interaction
		other.Patterns = append(other.Patterns, copied)
	}
	world.Applications = append([]application.Application{other}, world.Applications...)
	return world
}

// routeBasisUndefinedRouteWorld shares one capability between the two named
// operations but declares no http-api binding for cancel. The absent route must
// stay not-derived; it must not borrow approve's route.
func routeBasisUndefinedRouteWorld() ir.World {
	world := routeBasisSharedCapabilityWorld()
	for i := range world.Applications[0].Patterns {
		pattern := &world.Applications[0].Patterns[i]
		if pattern.ID != "order_entry.cancel_order" || pattern.Interaction == nil {
			continue
		}
		for j := range pattern.Interaction.Commands {
			bindings := make([]application.InteractionBinding, 0, len(pattern.Interaction.Commands[j].Bindings))
			for _, binding := range pattern.Interaction.Commands[j].Bindings {
				if binding.Entry != "http-api" {
					bindings = append(bindings, binding)
				}
			}
			pattern.Interaction.Commands[j].Bindings = bindings
		}
	}
	return world
}

func TestNamedActionRoutesAreBoundToTheirDeclaredPattern(t *testing.T) {
	type expectation struct {
		approveRoute string
		cancelRoute  string
	}
	cases := []struct {
		name  string
		world ir.World
		want  expectation
	}{
		{"declared routes", outcomeNamedActionMixedWorld(), expectation{"/orders/approve", "/orders/cancel"}},
		{"shared capability keeps each route", routeBasisSharedCapabilityWorld(), expectation{"/orders/approve", "/orders/cancel"}},
		{"another application does not take the route", routeBasisOtherApplicationWorld(), expectation{"/orders/approve", "/orders/cancel"}},
		{"undefined route stays not-derived", routeBasisUndefinedRouteWorld(), expectation{"/orders/approve", ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for id, wantRoute := range map[string]string{
				"order_entry.approve_order": tc.want.approveRoute,
				"order_entry.cancel_order":  tc.want.cancelRoute,
			} {
				assertOperationRoute(t, tc.world, id, wantRoute)
			}
		})
	}
}

func assertOperationRoute(t *testing.T, world ir.World, operationID, wantRoute string) {
	t.Helper()
	op := core.CanonicalID(operationID)
	contract, err := BuildOperationContract(world, "order_entry", op)
	if err != nil {
		t.Fatalf("%s contract: %v", operationID, err)
	}
	api, err := BuildOperationAPI(world, "order_entry", op)
	if err != nil {
		t.Fatalf("%s api: %v", operationID, err)
	}
	routes := make([]string, 0, len(api.Paths))
	for route := range api.Paths {
		routes = append(routes, route)
	}
	sort.Strings(routes)
	if wantRoute == "" {
		if len(routes) != 0 {
			t.Fatalf("%s has no declared http-api binding but API publishes %v", operationID, routes)
		}
		if api.XTeiTransport.Binding == "http-api" {
			t.Fatalf("%s has no declared http-api binding but transport claims http-api", operationID)
		}
		if contract.Execution != nil && contract.Execution.Delegation.Mode == "declared" {
			t.Fatalf("%s has no declared route but execution names %+v", operationID, contract.Execution.Delegation)
		}
	} else {
		if !reflect.DeepEqual(routes, []string{wantRoute}) {
			t.Fatalf("%s API routes=%v, want [%s]", operationID, routes, wantRoute)
		}
		if contract.Execution == nil ||
			contract.Execution.Delegation.Mode != "declared" ||
			contract.Execution.Delegation.Route != wantRoute {
			t.Fatalf("%s execution delegation=%+v, want declared route %s", operationID, contract.Execution, wantRoute)
		}
	}
	channel, err := BuildDialogueChannel(world, "order_entry", op)
	if err != nil {
		t.Fatalf("%s dialogue: %v", operationID, err)
	}
	found := false
	for _, projection := range channel.Projections {
		if projection.Channel != dialogueChannelHTTPAPI {
			continue
		}
		found = true
		if projection.Route != wantRoute {
			t.Fatalf("%s dialogue http-api route=%q, want %q", operationID, projection.Route, wantRoute)
		}
	}
	if !found {
		t.Fatalf("%s dialogue has no http-api projection", operationID)
	}
}

// TestUpdateDialogueAsksForTheRowKeyAndSkipsServerFixedValues pins the session
// completion boundary: a read-only business key is still a caller answer, while
// a server-fixed transition state is neither asked nor left unanswered.
func TestUpdateDialogueAsksForTheRowKeyAndSkipsServerFixedValues(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	cases := []struct {
		op     string
		want   []string
		values map[string]string
	}{
		{"order_entry.approve_order", []string{"memo", "order_id"}, map[string]string{"order_id": "1", "memo": "m"}},
		{"order_entry.cancel_order", []string{"memo", "order_id"}, map[string]string{"order_id": "1", "memo": "m"}},
		{"order_entry.update.sales.order", []string{"memo", "order_id", "status"}, map[string]string{"order_id": "1", "memo": "m", "status": "T"}},
	}
	for _, tc := range cases {
		t.Run(tc.op, func(t *testing.T) {
			op := core.CanonicalID(tc.op)
			plan, err := BuildDialogueTurnPlan(world, "order_entry", op, "gui-form")
			if err != nil {
				t.Fatalf("plan: %v", err)
			}
			var asked []string
			for _, turn := range plan.Turns {
				if turn.Kind == "ask" {
					asked = append(asked, turn.Slot)
				}
			}
			sort.Strings(asked)
			if !reflect.DeepEqual(asked, tc.want) {
				t.Fatalf("asks=%v, want %v (fixed state must not be asked)", asked, tc.want)
			}
			session, err := StartDialogueSession(world, "order_entry", op, "gui-form")
			if err != nil {
				t.Fatalf("session: %v", err)
			}
			remaining := append([]string(nil), session.Remaining...)
			sort.Strings(remaining)
			if !reflect.DeepEqual(remaining, tc.want) {
				t.Fatalf("remaining=%v, want %v", remaining, tc.want)
			}
			for _, name := range tc.want {
				binding, err := session.Answer(name, tc.values[name])
				if err != nil || !binding.Accepted {
					t.Fatalf("answer %s refused: accepted=%t reason=%q err=%v", name, binding.Accepted, binding.Reason, err)
				}
			}
			if !session.Complete() {
				t.Fatalf("session cannot complete; remaining=%v", session.Remaining)
			}
			if tc.op != "order_entry.update.sales.order" {
				if _, present := session.Inputs["status"]; present {
					t.Fatalf("fixed transition state was emitted as a caller input: %v", session.Inputs)
				}
			}
		})
	}
}

// TestTransitionDialogueDoesNotAdvertiseTheCLIRoute records the dependency: the
// CLI capability route does not apply a declared transition's source state,
// fixed target or guards, so the dialogue projection must not say that the CLI
// can drive the transition. The ordinary update here shares its capability with
// a transition, so it is not advertised either.
func TestTransitionDialogueDoesNotAdvertiseTheCLIRoute(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	for _, id := range []string{"order_entry.approve_order", "order_entry.cancel_order"} {
		channel, err := BuildDialogueChannel(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("dialogue %s: %v", id, err)
		}
		found := false
		for _, projection := range channel.Projections {
			if projection.Channel != dialogueChannelCLI {
				continue
			}
			found = true
			if projection.Support != dialogueChannelUnsupported {
				t.Fatalf("%s still advertises the CLI route for a transition: %+v", id, projection)
			}
		}
		if !found {
			t.Fatalf("%s has no CLI projection", id)
		}
	}
	ordinary, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary update dialogue: %v", err)
	}
	for _, projection := range ordinary.Projections {
		if projection.Channel == dialogueChannelCLI && projection.Support != dialogueChannelUnsupported {
			t.Fatalf("ordinary update shares its Capability with a transition, so the store refuses it: %+v", projection)
		}
	}
}

func routeCommand(id, capability, route string) application.Pattern {
	command := application.InteractionCommand{Capability: core.CanonicalID(capability)}
	if route != "" {
		command.Bindings = []application.InteractionBinding{{Entry: "http-api", Route: route, Method: "post", BodyFormat: "json"}}
	}
	return application.Pattern{ID: core.CanonicalID(id), Kind: application.PatternCommand,
		Capability:  core.CanonicalID(capability),
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{command}}}
}

// routeBasisOverriddenCreateWorld overrides the derived create with a Pattern of
// order_entry, while an application sorted before it routes the same capability.
func routeBasisOverriddenCreateWorld(ownRoute string) ir.World {
	world := outcomeNamedActionMixedWorld()
	world.Semantics[0].Capabilities = append(world.Semantics[0].Capabilities, semantic.Capability{
		ID: "sales.order.register", Inputs: []semantic.Parameter{{Name: "order", Type: "sales.order"}},
		Output: "sales.order", Effect: &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "sales.order"},
	})
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		routeCommand("order_entry.register", "sales.order.register", ownRoute))
	other := application.Application{ID: "aaa_intake", Patterns: []application.Pattern{
		routeCommand("aaa_intake.register", "sales.order.register", "/intake/register")}}
	world.Applications = append([]application.Application{other}, world.Applications...)
	return world
}

func TestOverriddenOperationUsesOnlyTheOverridingPatternRoute(t *testing.T) {
	const op = "order_entry.create.sales.order"
	for _, tc := range []struct{ name, ownRoute, want string }{
		{"own route wins over another application", "/orders/register", "/orders/register"},
		{"no own route publishes none", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := routeBasisOverriddenCreateWorld(tc.ownRoute)
			operation, ok := findOperation(DeriveOperationSurface(world, "order_entry"), op)
			if !ok || operation.OverriddenBy != "order_entry.register" {
				t.Fatalf("fixture must override the derived create: %+v", operation)
			}
			assertOperationRoute(t, world, op, tc.want)
		})
	}
}

func TestRouteComesFromTheCommandOfTheSameCapability(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	interaction := world.Applications[0].Patterns[0].Interaction
	foreign := routeCommand("order_entry.unused", "sales.order.cancel", "/orders/other-capability").Interaction.Commands
	interaction.Commands = append(foreign, interaction.Commands...)
	assertOperationRoute(t, world, "order_entry.approve_order", "/orders/approve")
}

// immutableAttributeWorld adds a required attribute no update may change.
func immutableAttributeWorld() ir.World {
	world := outcomeNamedActionMixedWorld()
	world.Semantics[0].Data[0].Attributes = append(world.Semantics[0].Data[0].Attributes, semantic.Attribute{
		ID: "sales.order.customer_code", Symbol: "customerCode", TypeRef: "std.code", Required: true, Immutable: true})
	world.Persistence[0].Columns = append(world.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute: "sales.order.customer_code", Column: "customer_code",
		Storage: persistence.StorageVarchar, Nullability: persistence.Required})
	world.Databases[0].Contracts[0].Writes = append(world.Databases[0].Contracts[0].Writes, "sales.order.customer_code")
	return world
}

func TestImmutableAttributeIsAskedOnCreateOnly(t *testing.T) {
	for _, tc := range []struct {
		op   string
		want []string
	}{
		{"order_entry.create.sales.order", []string{"customer_code", "memo", "order_id", "status"}},
		{"order_entry.update.sales.order", []string{"memo", "order_id", "status"}},
		{"order_entry.approve_order", []string{"memo", "order_id"}},
	} {
		t.Run(tc.op, func(t *testing.T) {
			session, err := StartDialogueSession(immutableAttributeWorld(), "order_entry", core.CanonicalID(tc.op), "gui-form")
			if err != nil {
				t.Fatalf("session: %v", err)
			}
			remaining := append([]string(nil), session.Remaining...)
			sort.Strings(remaining)
			if !reflect.DeepEqual(remaining, tc.want) {
				t.Fatalf("remaining=%v, want %v", remaining, tc.want)
			}
		})
	}
}

// TestCreateFormOffersRequiredImmutableAttribute fixes the form half of the
// create boundary. An immutable attribute cannot be changed by a later update,
// but a create still needs its first value: the form field is required and not
// read-only, and the dialogue slot says the same. On update the same field is
// read-only (and is not asked by the dialogue).
func TestCreateFormOffersRequiredImmutableAttribute(t *testing.T) {
	world := immutableAttributeWorld()
	create, err := BuildOperationForm(world, "order_entry", "order_entry.create.sales.order")
	if err != nil {
		t.Fatalf("create form: %v", err)
	}
	createField := formFieldOf(t, create, "customer_code")
	if !createField.Required || createField.ReadOnly || createField.FixedValue != "" {
		t.Fatalf("create form customer_code=%+v; want required, editable and not server-fixed", createField)
	}
	if len(create.FixedInputs) != 0 {
		t.Fatalf("create form fixed inputs=%+v", create.FixedInputs)
	}
	if create.UpdateScope != nil || len(create.ReadPreconditions) != 0 {
		t.Fatalf("create carries update-only scope/preconditions: scope=%+v preconditions=%+v", create.UpdateScope, create.ReadPreconditions)
	}
	createChannel, err := BuildDialogueChannel(world, "order_entry", "order_entry.create.sales.order")
	if err != nil {
		t.Fatalf("create dialogue: %v", err)
	}
	createSlot := dialogueSlotOf(t, createChannel, "customer_code")
	if !createSlot.Required || createSlot.ReadOnly || createSlot.FixedValue != "" {
		t.Fatalf("create dialogue customer_code=%+v; want required and answerable", createSlot)
	}

	update, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update form: %v", err)
	}
	updateField := formFieldOf(t, update, "customer_code")
	if updateField.ReadOnly != true || updateField.FixedValue != "" {
		t.Fatalf("update form customer_code=%+v; want read-only and not server-fixed", updateField)
	}
	updateChannel, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update dialogue: %v", err)
	}
	updateSlot := dialogueSlotOf(t, updateChannel, "customer_code")
	if !updateSlot.ReadOnly || updateSlot.FixedValue != "" {
		t.Fatalf("update dialogue customer_code=%+v; want read-only", updateSlot)
	}
	if update.ReadPreconditions != nil {
		for _, precondition := range update.ReadPreconditions {
			for _, name := range precondition.Fields {
				if name == "customer_code" {
					t.Fatalf("update ReadPreconditions offers the immutable attribute as an expected input: %+v", precondition)
				}
			}
		}
	}
	api, err := BuildOperationAPI(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update api: %v", err)
	}
	requestProperties := schemaProperties(t, api, "order_entry.update.sales.orderInput")
	if property, ok := requestProperties["customer_code"].(map[string]any); !ok || property["x-tei-editable"] != false {
		t.Fatalf("update request no longer states the immutable attribute is not editable: %+v", requestProperties["customer_code"])
	}
	expectedProperties, _ := requestProperties["expected"].(map[string]any)["properties"].(map[string]any)
	if _, offered := expectedProperties["customer_code"]; offered {
		t.Fatalf("expected object offers the immutable attribute as a mutable key: %+v", expectedProperties)
	}
	updateDeclared, err := DeriveDeclaredUpdate(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("update declared: %v", err)
	}
	if _, offered := updateDeclared.Mutable["customer_code"]; offered {
		t.Fatalf("DeclaredUpdate.Mutable offers the immutable attribute: %v", updateDeclared.Mutable)
	}
}

// TestUpdateRefusesACapabilityThatRequiresAnImmutableInput: the Command requires
// every declared input and the update request may not carry an immutable one, so
// the declaration leaves no request that can save. It is refused by name. The
// same declaration without that input still derives.
func TestUpdateRefusesACapabilityThatRequiresAnImmutableInput(t *testing.T) {
	const op = "order_entry.update.sales.order"
	bound, err := DeriveDeclaredUpdate(immutableAttributeWorld(), "order_entry", op)
	if err != nil {
		t.Fatalf("the Capability that does not ask for customer_code: %v", err)
	}
	for _, input := range []core.LocalName{"customer_code", "memo"} {
		world := immutableAttributeWorld()
		for i := range world.Semantics[0].Capabilities {
			if capability := &world.Semantics[0].Capabilities[i]; string(capability.ID) == bound.Capability {
				capability.Inputs = append(capability.Inputs, semantic.Parameter{Name: input, Type: "std.code"})
			}
		}
		_, err := DeriveDeclaredUpdate(world, "order_entry", op)
		if input == "memo" {
			if err != nil {
				t.Fatalf("a changeable Capability input is refused: %v", err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "requires input customer_code") {
			t.Fatalf("Capability requiring the immutable customer_code: err=%v", err)
		}
	}
}

// The update here is bound to sales.order.approve; each case moves the
// transitions relative to that capability.
func TestOrdinaryUpdateCLIProjectionFollowsTransitionCapability(t *testing.T) {
	withoutTransitions := func(keep core.CanonicalID) ir.World {
		world := outcomeNamedActionMixedWorld()
		for i := range world.Applications[0].Patterns {
			if pattern := &world.Applications[0].Patterns[i]; pattern.Capability != keep {
				pattern.Transition = nil
			}
		}
		return world
	}
	elsewhere := withoutTransitions("")
	foreign := routeCommand("aaa_intake.approve_order", "sales.order.approve", "/intake/approve")
	foreign.Transition = &application.Transition{Attribute: "sales.order.status", From: "F", To: "T"}
	elsewhere.Applications = append(elsewhere.Applications,
		application.Application{ID: "aaa_intake", Patterns: []application.Pattern{foreign}})

	for _, tc := range []struct {
		name  string
		world ir.World
		want  string
	}{
		{"no transition at all", withoutTransitions(""), dialogueChannelDerived},
		{"transition on another capability", withoutTransitions("sales.order.cancel"), dialogueChannelDerived},
		{"transition on the same capability", withoutTransitions("sales.order.approve"), dialogueChannelUnsupported},
		{"transition only in another application", elsewhere, dialogueChannelUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			channel, err := BuildDialogueChannel(tc.world, "order_entry", "order_entry.update.sales.order")
			if err != nil {
				t.Fatalf("dialogue: %v", err)
			}
			if channel.Binding != "sales.order.approve" {
				t.Fatalf("fixture binding=%q", channel.Binding)
			}
			var got []string
			for _, projection := range channel.Projections {
				if projection.Channel == dialogueChannelCLI {
					got = append(got, projection.Support)
				}
			}
			if !reflect.DeepEqual(got, []string{tc.want}) {
				t.Fatalf("CLI support=%v, want %s", got, tc.want)
			}
		})
	}
}
