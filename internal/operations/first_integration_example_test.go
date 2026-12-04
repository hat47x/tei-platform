package operations

import "testing"

// firstIntegrationRoot is the shipped example workspace that actually declares
// effect-rules. Without it, integration-surface could only be exercised against a
// synthetic World; this fixture makes the projection readable end to end from a
// real Workspace on disk, which is also what the example's README tells a reader
// to run.
const firstIntegrationRoot = "../../examples/first-integration"

// TestFirstIntegrationExampleDeclaresTwoConnectionsOnOneTrigger pins the shape of
// the shipped example: two rules on one triggering capability, both projected,
// neither collapsed into the other.
func TestFirstIntegrationExampleDeclaresTwoConnectionsOnOneTrigger(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace(firstIntegrationRoot, "")
	if err != nil {
		t.Fatalf("derive from the example workspace: %v", err)
	}
	if surface.Declarations.EffectRules != 2 {
		t.Fatalf("read %d effect rules, want the example's 2: %+v", surface.Declarations.EffectRules, surface.Declarations)
	}
	if len(surface.Connections) != 2 {
		t.Fatalf("projected %d connections, want 2", len(surface.Connections))
	}
	if len(surface.UnattributedRules) != 0 {
		t.Fatalf("the example's rules are unattributed: %+v", surface.UnattributedRules)
	}

	for _, connection := range surface.Connections {
		// Both rules hang off the same trigger; a projection that keyed by
		// trigger would have shown one.
		if connection.Trigger != "warehouse.pick.confirm" {
			t.Fatalf("%s trigger=%q, want warehouse.pick.confirm", connection.RuleID, connection.Trigger)
		}
		if len(connection.Unresolved) != 0 {
			t.Fatalf("%s reports gaps although its declared capabilities all exist: %+v", connection.RuleID, connection.Unresolved)
		}
		// The fixture's whole point: the intent is readable and the behaviour is
		// not.
		if connection.Delivery.Destination != IntegrationBehaviourNotDerived {
			t.Fatalf("%s invents a destination: %q", connection.RuleID, connection.Delivery.Destination)
		}
	}

	byRule := map[string]IntegrationConnection{}
	for _, connection := range surface.Connections {
		byRule[connection.RuleID] = connection
	}
	moves, ok := byRule["warehouse.pick.moves_stock"]
	if !ok {
		t.Fatalf("the stock-moving rule was not projected: %+v", surface.Connections)
	}
	if moves.Stage != "after-commit" || moves.EffectKind != "update" ||
		moves.ViaCapability != "warehouse.stock.consume" || moves.OnFailure != "compensate" {
		t.Fatalf("moves_stock=%+v", moves)
	}
	records, ok := byRule["warehouse.pick.records_movement"]
	if !ok {
		t.Fatalf("the movement-recording rule was not projected: %+v", surface.Connections)
	}
	if records.ViaCapability != "warehouse.movement.record" {
		t.Fatalf("records_movement via=%q", records.ViaCapability)
	}
	// A rule that declares no on-failure keeps the empty string rather than
	// inventing one.
	if records.OnFailure != "" {
		t.Fatalf("records_movement onFailure=%q, want empty", records.OnFailure)
	}
}

// TestFirstIntegrationExampleIsNarrowedByItsApplication pins that the example's
// application reaches the rules through the namespace it uses, so the filter is
// not a no-op on this fixture.
func TestFirstIntegrationExampleIsNarrowedByItsApplication(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace(firstIntegrationRoot, "stock_desk")
	if err != nil {
		t.Fatalf("derive for the example application: %v", err)
	}
	if len(surface.Connections) != 2 {
		t.Fatalf("the application uses the warehouse namespace, so both rules must be projected: %+v", surface.Connections)
	}

	unknown, err := IntegrationSurfaceWorkspace(firstIntegrationRoot, "no_such_application")
	if err != nil {
		t.Fatalf("derive for an unknown application: %v", err)
	}
	if len(unknown.Connections) != 0 {
		t.Fatalf("an unknown application projected %d connections", len(unknown.Connections))
	}
}
