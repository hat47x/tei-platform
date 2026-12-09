package operations

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// TestTheRelatedUpdateEffectsAreReadFromEffectRules fixes the minimal decision of
// #8011: an operation-level related-update facet reads the existing EffectRule
// declarations bound to the capability the operation runs through. The facet does
// not claim the rule ran; it copies the declaration.
func TestTheRelatedUpdateEffectsAreReadFromEffectRules(t *testing.T) {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "stock",
			EffectRules: []semantic.EffectRule{{
				ID:            "stock.movement.records_on_hand",
				OnCapability:  "stock.movement.record",
				Stage:         "in-transaction",
				EffectKind:    semantic.DataEffectUpdate,
				EffectData:    "stock.stock_item",
				ViaCapability: "stock.stock_item.apply_movement",
				OnFailure:     "reject",
			}},
		}},
	}
	facet := relatedUpdateEffectsFacet(world, "stock.movement.record")
	if facet.State != attributeFacetDeclared {
		t.Fatalf("state=%q, want declared", facet.State)
	}
	if len(facet.Rules) != 1 {
		t.Fatalf("rules=%+v", facet.Rules)
	}
	rule := facet.Rules[0]
	if rule.ID != "stock.movement.records_on_hand" || rule.OnCapability != "stock.movement.record" ||
		rule.Stage != "in-transaction" || rule.EffectKind != "update" || rule.EffectData != "stock.stock_item" ||
		rule.ViaCapability != "stock.stock_item.apply_movement" || rule.OnFailure != "reject" {
		t.Fatalf("rule=%+v", rule)
	}

	// No binding: the facet states why it could read nothing, not an empty list.
	unbound := relatedUpdateEffectsFacet(world, "")
	if unbound.State != attributeFacetNotDeclared || unbound.ReasonCode != reasonNoBoundCapability {
		t.Fatalf("unbound facet=%+v", unbound)
	}
	// A binding with no matching rule is a different gap, with a different code.
	noRule := relatedUpdateEffectsFacet(world, "stock.stock_count.record")
	if noRule.State != attributeFacetNotDeclared || noRule.ReasonCode != reasonNoEffectRuleForOperation {
		t.Fatalf("no-rule facet=%+v", noRule)
	}
	for _, limit := range AttributeContractAuthorityLimits() {
		if limit == "related-update-effects-are-declared-intent-not-proof-that-a-provider-ran-them" {
			return
		}
	}
	t.Fatal("authority limits do not state that declared effects are not execution proof")
}

// TestTheStockLedgerDeclaresRelatedUpdateEffects reads the example World the same
// way the CLI does and checks the facet against that World's declarations. The
// expectation is written from the example's effect-rule, not from the projection.
func TestTheStockLedgerDeclaresRelatedUpdateEffects(t *testing.T) {
	loaded, err := workspace.Load("../../examples/stock-ledger")
	if err != nil {
		t.Fatalf("load the stock-ledger example: %v", err)
	}
	contract, err := BuildOperationContract(loaded.World, "stock_ledger", "stock_ledger.create.stock.movement")
	if err != nil {
		t.Fatalf("derive the create contract: %v", err)
	}
	if contract.Binding == "" {
		t.Fatal("the create operation has no binding; the facet could not read an effect rule")
	}
	if contract.AttributeContract == nil {
		t.Fatal("the contract carries no attribute contract")
	}
	effects := contract.AttributeContract.RelatedUpdateEffects
	if effects.State != attributeFacetDeclared || len(effects.Rules) != 1 {
		t.Fatalf("relatedUpdateEffects=%+v", effects)
	}
	rule := effects.Rules[0]
	if rule.ID != "stock.movement.records_on_hand" || rule.OnCapability != "stock.movement.record" ||
		rule.Stage != "in-transaction" || rule.EffectKind != "update" ||
		rule.EffectData != "stock.stock_item" || rule.ViaCapability != "stock.stock_item.apply_movement" ||
		rule.OnFailure != "reject" {
		t.Fatalf("rule=%+v; want the example's effect-rule", rule)
	}
	// The effects are an operation-level facet: per-attribute facets still carry
	// only the relation's on-delete state, never an effect list.
	for _, facet := range contract.AttributeContract.Attributes {
		if facet.RelatedUpdates.State == attributeFacetDeclared && len(facet.RelatedUpdates.Relations) == 0 {
			t.Fatalf("facet %s states related updates without a relation: %+v", facet.Attribute, facet.RelatedUpdates)
		}
	}
}

// TestAnEffectRuleMutationMovesTheFacet is the negative direction: removing the
// declaration moves the facet to not-declared with the no-rule code.
func TestAnEffectRuleMutationMovesTheFacet(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{ID: "stock"}}}
	without := relatedUpdateEffectsFacet(world, "stock.movement.record")
	if without.State != attributeFacetNotDeclared || without.ReasonCode != reasonNoEffectRuleForOperation {
		t.Fatalf("empty world facet=%+v", without)
	}
}
