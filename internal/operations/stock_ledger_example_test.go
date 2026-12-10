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
	// The stock ledger declares two effect rules: the movement's on-hand rule
	// and the stock count's adjustment rule. A projection that collapsed them
	// into one, or keyed them by trigger, would hide one of the two
	// connections.
	if surface.Declarations.EffectRules != 9 {
		t.Fatalf("read %d effect rules, want the stock ledger's 9: %+v",
			surface.Declarations.EffectRules, surface.Declarations)
	}
	if len(surface.Connections) != 9 {
		t.Fatalf("projected %d connections, want 9: %+v", len(surface.Connections), surface.Connections)
	}
	if len(surface.UnattributedRules) != 0 {
		t.Fatalf("the stock ledger's rules are unattributed: %+v", surface.UnattributedRules)
	}

	byRule := map[string]IntegrationConnection{}
	for _, connection := range surface.Connections {
		if _, seen := byRule[connection.RuleID]; seen {
			t.Fatalf("the projection repeated %s", connection.RuleID)
		}
		byRule[connection.RuleID] = connection
	}
	moves, ok := byRule["stock.movement.records_on_hand"]
	if !ok {
		t.Fatalf("the movement's on-hand rule was not projected: %+v", surface.Connections)
	}
	// The stage is the load-bearing field: after-commit would let the movement
	// be recorded while the on hand stays behind, or the other way round.
	if moves.Stage != "in-transaction" {
		t.Fatalf("moves stage=%q, want in-transaction", moves.Stage)
	}
	if moves.EffectKind != "update" || moves.EffectData != "stock.stock_item" {
		t.Fatalf("moves effect=%+v", moves)
	}
	if moves.ViaCapability != "stock.stock_item.apply_movement" {
		t.Fatalf("moves viaCapability=%q, want stock.stock_item.apply_movement", moves.ViaCapability)
	}
	// A failure of the on-hand update rejects the recording, so the two never
	// disagree.
	if moves.OnFailure != "reject" {
		t.Fatalf("moves onFailure=%q, want reject", moves.OnFailure)
	}
	if len(moves.Unresolved) != 0 {
		t.Fatalf("the rule reports gaps although its declared capabilities all exist: %+v", moves.Unresolved)
	}
	// The rule says what runs and when; it does not say where it is reached.
	if moves.Delivery.Destination != IntegrationBehaviourNotDerived {
		t.Fatalf("the movement's rule invents a destination: %q", moves.Delivery.Destination)
	}
	// The stock count's adjustment rule is projected with its own trigger and
	// its own via-capability: the two connections are independent, and a
	// projection that merged them would make the adjustment look like the
	// movement's doing.
	// The shipment consumes the hold it names, in the arrival's own
	// transaction.
	consumes, ok := byRule["stock.movement.consumes_reservation"]
	if !ok {
		t.Fatalf("the consumption rule was not projected: %+v", surface.Connections)
	}
	if consumes.Stage != "in-transaction" || consumes.ViaCapability != "stock.reservation.consume" ||
		consumes.OnFailure != "reject" {
		t.Fatalf("consumes=%+v", consumes)
	}
	// The release lifts the waiting queue in the same transaction, through
	// the same fulfillment capability the arrival uses.
	relFills, ok := byRule["stock.reservation.release.fulfills_waiting"]
	if !ok {
		t.Fatalf("the release's fulfillment rule was not projected: %+v", surface.Connections)
	}
	if relFills.Trigger != "stock.reservation.release" || relFills.ViaCapability != "stock.reservation.fulfill" {
		t.Fatalf("relFills=%+v", relFills)
	}
	// The two after-commit holds are separate carriers: the projection (and a
	// reader) tells them apart by the capability, not by the payload.
	for id, via := range map[string]string{
		"stock.movement.reserves_reorder": "stock.reservation.place_reorder",
		"stock.movement.reserves_safety":  "stock.reservation.place_safety",
	} {
		rule, ok := byRule[id]
		if !ok {
			t.Fatalf("the rule %s was not projected: %+v", id, surface.Connections)
		}
		if rule.Stage != "after-commit" || string(rule.ViaCapability) != via || rule.OnFailure != "compensate" {
			t.Fatalf("%s=%+v", id, rule)
		}
	}
	// The compensation answers the failed hold by releasing it.
	releases, ok := byRule["stock.movement.releases_reorder"]
	if !ok {
		t.Fatalf("the release compensation rule was not projected: %+v", surface.Connections)
	}
	if releases.Stage != "compensation" || releases.ViaCapability != "stock.reservation.release" {
		t.Fatalf("releases=%+v", releases)
	}
	// The projection runs AFTER the recording transaction commits, through
	// its own capability. The stage is the load-bearing field here: an
	// in-transaction stage would make the projection part of the recording's
	// atomicity, which the business did not declare.
	projects, ok := byRule["stock.movement.projects_last_movement"]
	if !ok {
		t.Fatalf("the after-commit projection rule was not projected: %+v", surface.Connections)
	}
	if projects.Trigger != "stock.movement.record" {
		t.Fatalf("projects trigger=%q", projects.Trigger)
	}
	if projects.Stage != "after-commit" {
		t.Fatalf("projects stage=%q, want after-commit", projects.Stage)
	}
	if projects.ViaCapability != "stock.stock_item.project_last_movement" {
		t.Fatalf("projects viaCapability=%q", projects.ViaCapability)
	}
	counts, ok := byRule["stock.stock_count.adjusts_on_hand"]
	if !ok {
		t.Fatalf("the stock count's adjustment rule was not projected: %+v", surface.Connections)
	}
	if counts.Trigger != "stock.stock_count.record" {
		t.Fatalf("counts trigger=%q, want stock.stock_count.record", counts.Trigger)
	}
	if counts.Stage != "in-transaction" {
		t.Fatalf("counts stage=%q, want in-transaction", counts.Stage)
	}
	if counts.EffectKind != "update" || counts.EffectData != "stock.stock_item" {
		t.Fatalf("counts effect=%+v", counts)
	}
	if counts.ViaCapability != "stock.stock_item.adjust_to_count" {
		t.Fatalf("counts viaCapability=%q, want stock.stock_item.adjust_to_count", counts.ViaCapability)
	}
	if counts.OnFailure != "reject" {
		t.Fatalf("counts onFailure=%q, want reject", counts.OnFailure)
	}
	if counts.Delivery.Destination != IntegrationBehaviourNotDerived {
		t.Fatalf("the count's rule invents a destination: %q", counts.Delivery.Destination)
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
