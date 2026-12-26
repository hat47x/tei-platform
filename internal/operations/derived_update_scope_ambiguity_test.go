package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

const derivedUpdateOperation = "order_entry.update.sales.order"

func derivedScopeWorld() ir.World {
	return updateInputBindingWorld(
		[]semantic.Parameter{
			{Name: "order_id", Type: "std.code"},
			{Name: "status", Type: "sales.order_status"},
		},
		[]application.CommandInputBinding{
			{Name: "order_id", Attribute: "sales.order.order_id"},
			{Name: "status", Attribute: "sales.order.status"},
		},
	)
}

func boundRouteCommand(id, capability, route, name string, attribute core.CanonicalID) application.Pattern {
	pattern := routeCommand(id, capability, route)
	pattern.Interaction.Commands[0].Inputs = []application.CommandInputBinding{{Name: name, Attribute: attribute}}
	return pattern
}

// TestNormalDerivedUpdateKeepsItsOwnRouteAndScope is the baseline for the
// derived-operation resolution: no declared basis, one http-api Pattern for the
// Capability in its own application, and one record Pattern. Its route and
// narrowed scope are unchanged.
func TestNormalDerivedUpdateKeepsItsOwnRouteAndScope(t *testing.T) {
	world := derivedScopeWorld()
	contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("a normal derived update: %v", err)
	}
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived || len(contract.UpdateScope.Attributes) != 1 ||
		contract.UpdateScope.Attributes[0] != "sales.order.status" {
		t.Fatalf("normal derived update scope=%+v, want [sales.order.status]", contract.UpdateScope)
	}
	api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("a normal derived update API: %v", err)
	}
	if len(api.Paths) != 1 {
		t.Fatalf("normal derived update routes=%v, want the one /orders/approve route", api.Paths)
	}
	if _, ok := api.Paths["/orders/approve"]; !ok {
		t.Fatalf("normal derived update lost its route: %v", api.Paths)
	}
	update, err := DeriveDeclaredUpdate(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("a normal derived update must still derive: %v", err)
	}
	if update.Mutable["status"] != "sales.order.status" {
		t.Fatalf("normal derived update Mutable=%v", update.Mutable)
	}
}

// TestDerivedUpdateRefusesAnotherRouteForTheSameCapability fails closed when a
// second Pattern in its application declares another http-api route for the
// same Capability. The derived operation has no declared basis to choose one.
func TestDerivedUpdateRefusesAnotherRouteForTheSameCapability(t *testing.T) {
	for _, tc := range []struct {
		name      string
		unrelated application.Pattern
	}{
		{"misbound", boundRouteCommand("order_entry.aaa_unrelated", "sales.order.approve", "/orders/unrelated", "status", "sales.order.memo")},
		{"correctly bound", boundRouteCommand("order_entry.aaa_unrelated", "sales.order.approve", "/orders/unrelated", "status", "sales.order.status")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := derivedScopeWorld()
			world.Applications[0].Patterns = append([]application.Pattern{tc.unrelated}, world.Applications[0].Patterns...)
			_, err := BuildOperationContract(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
			if err == nil || !strings.Contains(err.Error(), "more than one http-api binding") {
				t.Fatalf("ambiguous derived route was not refused: %v", err)
			}
		})
	}
}

// TestDerivedUpdateDoesNotBorrowAnotherApplicationsRoute: another Application
// using the same Capability must neither change this operation's route nor
// widen its scope. If this application has no own route, the route is absent
// (not borrowed), so the derived update fails closed.
func TestDerivedUpdateDoesNotBorrowAnotherApplicationsRoute(t *testing.T) {
	world := derivedScopeWorld()
	foreign := boundRouteCommand("aaa_intake.approve_order", "sales.order.approve", "/intake/approve", "status", "sales.order.memo")
	world.Applications = append([]application.Application{
		{ID: "aaa_intake", Patterns: []application.Pattern{foreign}},
	}, world.Applications...)

	contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("another application's Pattern broke the local derived operation: %v", err)
	}
	if len(contract.UpdateScope.Attributes) != 1 || contract.UpdateScope.Attributes[0] != "sales.order.status" {
		t.Fatalf("another application's Pattern widened the local scope: %v", contract.UpdateScope.Attributes)
	}
	api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	if _, borrowed := api.Paths["/intake/approve"]; borrowed {
		t.Fatalf("derived update borrowed another application's route: %v", api.Paths)
	}
	if _, own := api.Paths["/orders/approve"]; !own {
		t.Fatalf("derived update lost its own application's route: %v", api.Paths)
	}

	// Remove this application's only route Pattern. The foreign route remains
	// but must not be borrowed: the derived update has no route and fails.
	withoutOwnRoute := world
	kept := make([]application.Pattern, 0, len(withoutOwnRoute.Applications[1].Patterns))
	for _, pattern := range withoutOwnRoute.Applications[1].Patterns {
		if pattern.ID != "order_entry.approve_order" {
			kept = append(kept, pattern)
		}
	}
	withoutOwnRoute.Applications = append([]application.Application(nil), world.Applications...)
	withoutOwnRoute.Applications[1].Patterns = kept
	api, err = BuildOperationAPI(withoutOwnRoute, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err != nil {
		t.Fatalf("api without an own route: %v", err)
	}
	if len(api.Paths) != 0 {
		t.Fatalf("derived update borrowed a route when its own application declared none: %v", api.Paths)
	}
	if _, err := DeriveDeclaredUpdate(withoutOwnRoute, "order_entry", core.CanonicalID(derivedUpdateOperation)); err == nil {
		t.Fatal("a derived update with no route in its own application derived by borrowing another application's route")
	}
}

// TestDeclaredOperationKeepsItsOwnRouteAheadOfAnotherApplication: a named
// operation's declared basis still identifies its own Pattern. Another
// application using the same Capability cannot take its route or widen its
// scope; the ambiguity rule for derived operations does not apply to it.
func TestDeclaredOperationKeepsItsOwnRouteAheadOfAnotherApplication(t *testing.T) {
	world := derivedScopeWorld()
	foreign := boundRouteCommand("aaa_intake.approve_order", "sales.order.approve", "/intake/approve", "status", "sales.order.memo")
	world.Applications = append([]application.Application{
		{ID: "aaa_intake", Patterns: []application.Pattern{foreign}},
	}, world.Applications...)
	const operation = "order_entry.approve_order"
	contract, err := BuildOperationContract(world, "order_entry", core.CanonicalID(operation))
	if err != nil {
		t.Fatalf("another application's Pattern broke the declared operation: %v", err)
	}
	if len(contract.UpdateScope.Attributes) != 1 || contract.UpdateScope.Attributes[0] != "sales.order.status" {
		t.Fatalf("another application's Pattern widened the declared scope: %v", contract.UpdateScope.Attributes)
	}
	api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(operation))
	if err != nil {
		t.Fatalf("api: %v", err)
	}
	if _, own := api.Paths["/orders/approve"]; !own {
		t.Fatalf("declared operation lost its own route: %v", api.Paths)
	}
	if _, borrowed := api.Paths["/intake/approve"]; borrowed {
		t.Fatalf("declared operation took another application's route: %v", api.Paths)
	}
}

// TestDerivedUpdateRefusesMultipleRecordPatterns: more than one record Pattern
// for the target Data and Capability is ambiguous; it must not combine their
// bindings into the scope or pick one by iteration order.
func TestDerivedUpdateRefusesMultipleRecordPatterns(t *testing.T) {
	world := derivedScopeWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns, application.Pattern{
		ID: "order_entry.other_actions", Kind: application.PatternRecord, Data: "sales.order",
		Interaction: &application.Interaction{Commands: []application.InteractionCommand{{Capability: "sales.order.approve"}}},
	})
	_, err := BuildOperationContract(world, "order_entry", core.CanonicalID(derivedUpdateOperation))
	if err == nil || !strings.Contains(err.Error(), "more than one record Pattern") {
		t.Fatalf("multiple record Patterns were not refused: %v", err)
	}
}
