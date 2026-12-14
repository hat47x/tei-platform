package main

import (
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

// stockLedgerRoot is the second business application's workspace. The slice
// writes the capability it declares; this test checks that the capability the
// slice invokes is the one the Workspace declares, by name and by effect.
//
// Without this, the slice and the Workspace could drift: the slice would keep
// writing a movement while the Workspace declared a different capability, and
// every other test would still pass because none of them reads the Workspace.
const stockLedgerRoot = "../../examples/stock-ledger"

// TestStockLedgerDeclaresTheCapabilityTheSliceInvokes pins the join between the
// declaration and the write.
//
// The slice invokes scope {application stock_ledger, capability
// stock.movement.record, action create}. The Workspace must declare that
// capability with that effect, and the command Pattern must point at it.
func TestStockLedgerDeclaresTheCapabilityTheSliceInvokes(t *testing.T) {
	loaded, err := workspace.Load(stockLedgerRoot)
	if err != nil {
		t.Fatalf("load the stock ledger workspace: %v", err)
	}

	var declaredEffectKind string
	var declaredEffectData core.CanonicalID
	found := false
	for _, namespace := range loaded.World.Semantics {
		for _, capability := range namespace.Capabilities {
			if capability.ID != sliceCapability {
				continue
			}
			found = true
			if capability.Effect == nil {
				t.Fatalf("capability %s declares no effect", sliceCapability)
			}
			declaredEffectKind = string(capability.Effect.Kind)
			declaredEffectData = capability.Effect.Data
		}
	}
	if !found {
		t.Fatalf("the Workspace does not declare capability %s", sliceCapability)
	}
	// The slice creates a movement; the capability must declare the same thing.
	if declaredEffectKind != "create" || declaredEffectData != "stock.movement" {
		t.Fatalf("capability %s declares effect %s/%s, want create/stock.movement",
			sliceCapability, declaredEffectKind, declaredEffectData)
	}

	// The command Pattern must bind that capability, and the custom-go
	// realization must bind it to this application. Without the realization the
	// product has no way to reach the write.
	//
	// A Workspace can declare several command Patterns (this one declares two:
	// record a movement, record a stock count), so the test looks for the
	// Pattern that points at THIS capability rather than taking the last one
	// it happens to see. Measured: taking the last one made this test fail as
	// soon as a second command Pattern was added.
	commandCapabilityFound := false
	for _, app := range loaded.World.Applications {
		if app.ID != sliceApplication {
			continue
		}
		for _, pattern := range app.Patterns {
			if pattern.Kind == "command" && pattern.Capability == sliceCapability {
				commandCapabilityFound = true
			}
		}
	}
	if !commandCapabilityFound {
		t.Fatalf("no command Pattern points at %q", sliceCapability)
	}

	bound := false
	for _, binding := range loaded.World.Bindings {
		if binding.Application == sliceApplication && binding.Capability == sliceCapability {
			bound = true
		}
	}
	if !bound {
		t.Fatalf("no custom-go binding from %s to %s: %+v", sliceApplication, sliceCapability, loaded.World.Bindings)
	}
}

// TestStockLedgerAppliesTheOnHandEffectRule pins that the Workspace declares
// the in-transaction rule that keeps the on hand in step with the movements,
// with the stage and the failure handling that make it atomic.
//
// The slice's owner routine performs this update in the same transaction as the
// movement; the declaration says so, and the two must agree about WHICH
// capability performs it.
func TestStockLedgerAppliesTheOnHandEffectRule(t *testing.T) {
	loaded, err := workspace.Load(stockLedgerRoot)
	if err != nil {
		t.Fatalf("load the stock ledger workspace: %v", err)
	}
	// The movement's capability carries TWO effect rules now: the on-hand
	// update (records_on_hand) and the waiting-queue fulfillment
	// (fulfills_waiting). This test is named for the on-hand one, so it
	// examines THAT rule by id rather than the last rule the loop happens to
	// see. Measured: iterating without the id check made this test read the
	// fulfillment rule and fail on its effect data.
	const onHandRuleID = "stock.movement.records_on_hand"
	found := false
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.EffectRules {
			if rule.ID != onHandRuleID {
				continue
			}
			found = true
			if rule.OnCapability != sliceCapability {
				t.Fatalf("rule %s runs on %q, want %q", onHandRuleID, rule.OnCapability, sliceCapability)
			}
			if rule.Stage != "in-transaction" {
				t.Fatalf("rule %s runs at %q, want in-transaction", rule.ID, rule.Stage)
			}
			if rule.EffectKind != "update" || rule.EffectData != "stock.stock_item" {
				t.Fatalf("rule %s changes %s/%s, want update/stock.stock_item",
					rule.ID, rule.EffectKind, rule.EffectData)
			}
			if rule.ViaCapability != "stock.stock_item.apply_movement" {
				t.Fatalf("rule %s performs via %q, want stock.stock_item.apply_movement",
					rule.ID, rule.ViaCapability)
			}
			// The recording is rolled back with the on-hand update, so the two
			// never disagree.
			if rule.OnFailure != "reject" {
				t.Fatalf("rule %s handles failure with %q, want reject", rule.ID, rule.OnFailure)
			}
		}
	}
	if !found {
		t.Fatalf("the Workspace declares no effect rule %s", onHandRuleID)
	}
}
