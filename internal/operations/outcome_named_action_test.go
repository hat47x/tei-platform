package operations

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// outcomeNamedActionWorld is the minimal synthetic example for two explicit
// state actions that share one update effect. The capability outcomes name
// different business results and the two command Patterns name different
// actions. The world is intentionally independent of every product workspace.
func outcomeNamedActionWorld() ir.World {
	world := surfaceTestWorld(database.AccessReadWrite, true)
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
	world := outcomeNamedActionWorld()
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
		if len(contract.Outcomes) != 1 || contract.Outcomes[0].Name != core.LocalName(outcome) {
			t.Fatalf("named action %s contract lost its outcome %s: %+v", id, outcome, contract.Outcomes)
		}
		api, err := BuildOperationAPI(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("named action %s must keep its operation API: %v", id, err)
		}
		if api.XTeiOperation.Kind != "update" || api.XTeiOperation.Binding == "" {
			t.Fatalf("named action %s API lost its kind or binding: %+v", id, api.XTeiOperation)
		}
	}

	missing := 0
	for _, gap := range surface.Gaps {
		if gap.Target == "sales.order" && gap.Kind == "update" &&
			strings.Contains(gap.Detail, "no source state, target state or guard") {
			missing++
		}
	}
	if missing != 2 {
		t.Fatalf("the missing state precondition must be stated for both named actions: %+v", surface.Gaps)
	}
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
	}{
		"order_entry.approve_order": {route: "/orders/approve", capability: "sales.order.approve"},
		"order_entry.cancel_order":  {route: "/orders/cancel", capability: "sales.order.cancel"},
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
		if update.Pattern != "order_entry.order_actions" {
			t.Fatalf("named action %s pattern = %q, want the shared record action pattern", id, update.Pattern)
		}
	}
}
