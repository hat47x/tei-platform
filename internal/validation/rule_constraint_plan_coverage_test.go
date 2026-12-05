package validation_test

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// A validation kind the plan does not look at is absent from Plans. Before the
// plan named the kinds it covers, that absence was indistinguishable from
// "this rule needs no constraint": a reader could not tell a rule the plan had
// answered from one it had never considered.
//
// The expectations below are written from the plan's purpose, not from its
// implementation: the kinds it answers for are the two that a column constraint
// or a column's nullability can settle without a CHECK constraint, and every
// other kind a World declares must be named with a reason.

// TestPlanNamesTheKindsItCovers fixes the reported coverage. A kind added to
// plannedKinds without a matching pass in the planner would be a lie, so the
// two are checked together.
func TestPlanNamesTheKindsItCovers(t *testing.T) {
	plan := validation.PlanRulePhysicalEnforcement(enforcementWorld())
	want := map[string]bool{
		string(semantic.ValidationRelationUnique): true,
		string(semantic.ValidationRequiredIf):     true,
	}
	if len(plan.PlannedKinds) != len(want) {
		t.Fatalf("plannedKinds=%v, want exactly %d kinds", plan.PlannedKinds, len(want))
	}
	for _, kind := range plan.PlannedKinds {
		if !want[kind] {
			t.Fatalf("the plan claims to cover %q, which it does not answer for", kind)
		}
	}
	// An empty World reports the same coverage: the list is what the plan looks
	// at, not what the World happens to declare.
	empty := validation.PlanRulePhysicalEnforcement(emptyWorld())
	if len(empty.PlannedKinds) != len(plan.PlannedKinds) {
		t.Fatalf("an empty World changed the reported coverage: %v vs %v", empty.PlannedKinds, plan.PlannedKinds)
	}
}

// TestPlanNamesUnplannedKindsWithAReason fixes the other half. A rule of a kind
// the plan does not look at must produce an explicit entry, so its absence from
// Plans is a stated gap.
func TestPlanNamesUnplannedKindsWithAReason(t *testing.T) {
	world := enforcementWorld()
	world.Semantics[0].Validations = []semantic.Validation{
		{
			ID: "sales.order_line.quantity_positive", Symbol: "quantityPositive",
			Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity",
		},
		{
			ID: "sales.order_line.delivered_not_after_due", Symbol: "deliveredNotAfterDue",
			Kind:      semantic.ValidationNotAfter,
			Attribute: "sales.order_line.item_code", Compared: "sales.order_line.quantity",
		},
	}
	plan := validation.PlanRulePhysicalEnforcement(world)
	if len(plan.Plans) != 0 {
		t.Fatalf("plans=%+v, want none: neither kind is answered by this plan", plan.Plans)
	}
	want := map[string]bool{
		string(semantic.ValidationPositive): false,
		string(semantic.ValidationNotAfter): false,
	}
	for _, entry := range plan.UnplannedKinds {
		if _, known := want[entry.Kind]; !known {
			t.Fatalf("unexpected unplanned kind %q", entry.Kind)
		}
		want[entry.Kind] = true
		if entry.Reason == "" {
			t.Fatalf("kind %q has no reason; an unexplained gap is the defect this report exists to fix", entry.Kind)
		}
	}
	for kind, seen := range want {
		if !seen {
			t.Fatalf("kind %q is declared by a rule but is neither planned nor named as unplanned", kind)
		}
	}
}

// A World whose rules are all of planned kinds has no unplanned entries: the
// report must not invent a gap that does not exist.
func TestPlanReportsNoUnplannedKindWhenEveryRuleIsCovered(t *testing.T) {
	world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
	// Keep only the two planned kinds.
	var kept []semantic.Validation
	for _, rule := range world.Semantics[0].Validations {
		if rule.Kind == semantic.ValidationRelationUnique || rule.Kind == semantic.ValidationRequiredIf {
			kept = append(kept, rule)
		}
	}
	world.Semantics[0].Validations = kept
	plan := validation.PlanRulePhysicalEnforcement(world)
	if len(plan.UnplannedKinds) != 0 {
		t.Fatalf("unplannedKinds=%+v on a World whose every rule is covered", plan.UnplannedKinds)
	}
}

// The unplanned list names each kind once, however many rules declare it.
func TestPlanNamesAnUnplannedKindOnce(t *testing.T) {
	world := enforcementWorld()
	world.Semantics[0].Validations = []semantic.Validation{
		{ID: "a", Symbol: "a", Kind: semantic.ValidationPositive, Attribute: "sales.order_line.quantity"},
		{ID: "b", Symbol: "b", Kind: semantic.ValidationPositive, Attribute: "sales.order_line.line_number"},
	}
	plan := validation.PlanRulePhysicalEnforcement(world)
	count := 0
	for _, entry := range plan.UnplannedKinds {
		if entry.Kind == string(semantic.ValidationPositive) {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("the positive kind was listed %d times, want once", count)
	}
}

func emptyWorld() ir.World {
	return ir.World{}
}
