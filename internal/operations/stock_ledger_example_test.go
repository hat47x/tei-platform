package operations

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// stockLedgerRoot is the second business application's workspace. It declares
// the effect rule that keeps the stock on hand in step with the recorded
// movements, so the projection can be read end to end from a real Workspace on
// disk rather than from a synthetic World.
const stockLedgerRoot = "../../examples/stock-ledger"

// TestStockLedgerExampleProjectsTheOnHandEffectRule pins the shape the stock
// ledger declares: recording a movement updates the stock item's on hand in the
// same transaction, through a named capability, and a failure of that update
// rejects the recording rather than leaving the two apart.
//
// The expectations are read from the declarations, not from a copy of them: a
// projection that dropped the stage or the via-capability would still list the
// rule, so each field is checked on its own.
func TestStockLedgerExampleProjectsTheOnHandEffectRule(t *testing.T) {
	surface, err := IntegrationSurfaceWorkspace(stockLedgerRoot, "")
	if err != nil {
		t.Fatalf("derive from the stock ledger workspace: %v", err)
	}
	if surface.Declarations.EffectRules != 1 {
		t.Fatalf("read %d effect rules, want the stock ledger's 1: %+v",
			surface.Declarations.EffectRules, surface.Declarations)
	}
	if len(surface.Connections) != 1 {
		t.Fatalf("projected %d connections, want 1: %+v", len(surface.Connections), surface.Connections)
	}
	if len(surface.UnattributedRules) != 0 {
		t.Fatalf("the stock ledger's rule is unattributed: %+v", surface.UnattributedRules)
	}

	connection := surface.Connections[0]
	if connection.RuleID != "stock.movement.records_on_hand" {
		t.Fatalf("ruleId=%q", connection.RuleID)
	}
	if connection.Trigger != "stock.movement.record" {
		t.Fatalf("trigger=%q, want stock.movement.record", connection.Trigger)
	}
	// The stage is the load-bearing field: after-commit would let the movement
	// be recorded while the on hand stays behind, or the other way round.
	if connection.Stage != "in-transaction" {
		t.Fatalf("stage=%q, want in-transaction", connection.Stage)
	}
	if connection.EffectKind != "update" || connection.EffectData != "stock.stock_item" {
		t.Fatalf("effect=%+v", connection)
	}
	if connection.ViaCapability != "stock.stock_item.apply_movement" {
		t.Fatalf("viaCapability=%q, want stock.stock_item.apply_movement", connection.ViaCapability)
	}
	// A failure of the on-hand update rejects the recording, so the two never
	// disagree.
	if connection.OnFailure != "reject" {
		t.Fatalf("onFailure=%q, want reject", connection.OnFailure)
	}
	if len(connection.Unresolved) != 0 {
		t.Fatalf("the rule reports gaps although its declared capabilities all exist: %+v", connection.Unresolved)
	}
	// The rule says what runs and when; it does not say where it is reached.
	if connection.Delivery.Destination != IntegrationBehaviourNotDerived {
		t.Fatalf("the rule invents a destination: %q", connection.Delivery.Destination)
	}
}

// TestStockLedgerExampleDeclaresBothEffectsSeparately pins the reason the rule
// exists at all: a capability carries ONE effect, so "record the movement" and
// "move the on hand" are two capabilities joined by the rule. A single
// capability with two effects would be a different meaning, and one with the
// on-hand effect alone would not record anything.
//
// The capabilities are read from the Workspace's own World, so the test
// follows the declarations rather than a copy of them.
func TestStockLedgerExampleDeclaresBothEffectsSeparately(t *testing.T) {
	loaded, err := workspace.Load(stockLedgerRoot)
	if err != nil {
		t.Fatalf("load the stock ledger workspace: %v", err)
	}
	effects := map[core.CanonicalID]semantic.DataEffectKind{}
	for _, namespace := range loaded.World.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.Effect == nil {
				continue
			}
			effects[capability.ID] = capability.Effect.Kind
		}
	}
	// The recording capability creates the movement.
	if got := effects["stock.movement.record"]; got != semantic.DataEffectCreate {
		t.Fatalf("stock.movement.record effect=%q, want create", got)
	}
	// The on-hand capability updates the stock item.
	if got := effects["stock.stock_item.apply_movement"]; got != semantic.DataEffectUpdate {
		t.Fatalf("stock.stock_item.apply_movement effect=%q, want update", got)
	}
}
