package validation_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// A `required-if` rule states an implication: if the trigger attribute holds a
// value, the required attribute must hold one too. Whether a physical column
// constraint already enforces it depends on the two columns' nullability, and
// this test fixes each case from that definition.
//
// The rule under test reads:
//
//	sales.order_line.discount_reason is required when
//	sales.order_line.discount holds a value
//
// A row may hold a discount and no reason, which the rule forbids.
func requiredIfWorld(triggerNullability, requiredNullability persistence.Nullability) (ir.World, []core.CanonicalID) {
	world := enforcementWorld()
	data := &world.Semantics[0].Data[1]
	data.Attributes = append(data.Attributes,
		semantic.Attribute{ID: "sales.order_line.discount", Symbol: "discount", TypeRef: "std.decimal", Required: triggerNullability == persistence.Required},
		semantic.Attribute{ID: "sales.order_line.discount_reason", Symbol: "discountReason", TypeRef: "std.text", Required: requiredNullability == persistence.Required},
	)
	world.Semantics[0].Validations = []semantic.Validation{{
		ID:        "sales.order_line.discount_reason_required",
		Symbol:    "discountReasonRequired",
		Kind:      semantic.ValidationRequiredIf,
		Attribute: "sales.order_line.discount_reason",
		Compared:  "sales.order_line.discount",
	}}
	world.Persistence[0].Columns = append(world.Persistence[0].Columns,
		persistence.ColumnMapping{Attribute: "sales.order_line.discount", Column: "discount", Storage: persistence.StorageDecimal, Nullability: triggerNullability},
		persistence.ColumnMapping{Attribute: "sales.order_line.discount_reason", Column: "discount_reason", Storage: persistence.StorageVarchar, Nullability: requiredNullability},
	)
	return world, []core.CanonicalID{"sales.order_line.discount", "sales.order_line.discount_reason"}
}

// TestRequiredIfPlanDecidesFromColumnNullability fixes the three cases the
// implication's meaning gives.
func TestRequiredIfPlanDecidesFromColumnNullability(t *testing.T) {
	t.Run("the required column is NOT NULL, so the consequent always holds", func(t *testing.T) {
		world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
		plan := findRequiredIfPlan(t, validation.PlanRulePhysicalEnforcement(world))
		if plan.Status != "enforced" {
			t.Fatalf("status=%q reason=%s; a required column satisfies the implication whatever the trigger holds",
				plan.Status, plan.Reason)
		}
		if plan.Columns[1] != "discount_reason" {
			t.Fatalf("columns=%v, want the required column second", plan.Columns)
		}
	})

	t.Run("the trigger column is NOT NULL, so the rule reduces to the required column being required", func(t *testing.T) {
		world, _ := requiredIfWorld(persistence.Required, persistence.Required)
		plan := findRequiredIfPlan(t, validation.PlanRulePhysicalEnforcement(world))
		if plan.Status != "enforced" {
			t.Fatalf("status=%q reason=%s; with a required trigger the rule says the required column must be required, and it is",
				plan.Status, plan.Reason)
		}
	})

	t.Run("both columns are optional, so no column constraint enforces it", func(t *testing.T) {
		world, _ := requiredIfWorld(persistence.Optional, persistence.Optional)
		plan := findRequiredIfPlan(t, validation.PlanRulePhysicalEnforcement(world))
		if plan.Status != "blocked" {
			t.Fatalf("status=%q reason=%s; a row could hold a discount and no reason, so nothing enforces the rule",
				plan.Status, plan.Reason)
		}
		if plan.SuggestedName != "" {
			t.Fatalf("a blocked plan proposed a constraint name %q; the plan does not write CHECK constraints",
				plan.SuggestedName)
		}
	})
}

// A required-if rule whose two attributes are not both stored by the mapping
// cannot be constrained by a column, so it is blocked with the reason named.
func TestRequiredIfPlanBlocksAnUnstoredAttribute(t *testing.T) {
	world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
	// Drop the required column from the mapping; the attribute is then
	// declared by the Data but stored nowhere.
	kept := world.Persistence[0].Columns[:0]
	for _, column := range world.Persistence[0].Columns {
		if column.Attribute == "sales.order_line.discount_reason" {
			continue
		}
		kept = append(kept, column)
	}
	world.Persistence[0].Columns = kept
	plan := findRequiredIfPlan(t, validation.PlanRulePhysicalEnforcement(world))
	if plan.Status != "blocked" {
		t.Fatalf("status=%q; an attribute the table does not hold cannot be constrained", plan.Status)
	}
}

// A required-if rule whose two attributes no single Data declares is not this
// plan's business: no table stores both, so nothing can be said about a column
// constraint. Removing the trigger attribute from the Data leaves the pair
// unowned.
func TestRequiredIfPlanSkipsAttributesNoDataOwns(t *testing.T) {
	world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
	// Drop the trigger attribute from the Data that declares it, so no Data
	// declares both attributes of the pair.
	kept := world.Semantics[0].Data[1].Attributes[:0]
	for _, attribute := range world.Semantics[0].Data[1].Attributes {
		if attribute.ID == "sales.order_line.discount" {
			continue
		}
		kept = append(kept, attribute)
	}
	world.Semantics[0].Data[1].Attributes = kept
	for _, plan := range validation.PlanRulePhysicalEnforcement(world).Plans {
		if plan.Kind == string(semantic.ValidationRequiredIf) {
			t.Fatalf("a pair no Data declares was reported: %+v", plan)
		}
	}
}

// The plan must not mix the two kinds: a relation-unique rule still answers
// from its unique constraint, and a required-if rule still answers from its
// columns, in one report.
func TestPlanReportsBothKindsWithoutMixingThem(t *testing.T) {
	world, _ := requiredIfWorld(persistence.Optional, persistence.Required)
	// Keep the relation-unique rule the fixture already declares beside the
	// required-if rule this test adds.
	world.Semantics[0].Validations = append([]semantic.Validation{{
		ID:        "sales.order.lines.line_number_unique",
		Symbol:    "lineNumberUnique",
		Kind:      semantic.ValidationRelationUnique,
		Relation:  "sales.order.lines",
		Attribute: "sales.order_line.line_number",
	}}, world.Semantics[0].Validations...)
	plans := validation.PlanRulePhysicalEnforcement(world).Plans
	var unique, required int
	for _, plan := range plans {
		switch plan.Kind {
		case string(semantic.ValidationRelationUnique):
			unique++
		case string(semantic.ValidationRequiredIf):
			required++
		}
	}
	if unique != 1 || required != 1 {
		t.Fatalf("plans=%+v, want one of each kind kept apart", plans)
	}
}

func findRequiredIfPlan(t *testing.T, table validation.RuleConstraintPlanTable) validation.RuleConstraintPlan {
	t.Helper()
	for _, plan := range table.Plans {
		if plan.Kind == string(semantic.ValidationRequiredIf) {
			return plan
		}
	}
	t.Fatalf("no required-if plan in %+v", table.Plans)
	return validation.RuleConstraintPlan{}
}

// A required-if rule is never rendered as a UNIQUE statement. The SQL renderer
// emits statements only for `proposed` plans, and a required-if plan is only
// ever enforced or blocked, so an implication can never turn into a uniqueness
// constraint. This test states that invariant so a later change that starts
// proposing required-if plans cannot emit the wrong statement kind silently.
func TestRequiredIfPlansNeverRenderAsUniqueStatements(t *testing.T) {
	for _, nullability := range []struct {
		name               string
		trigger, required_ persistence.Nullability
	}{
		{"both required", persistence.Required, persistence.Required},
		{"required column only", persistence.Optional, persistence.Required},
		{"both optional", persistence.Optional, persistence.Optional},
	} {
		t.Run(nullability.name, func(t *testing.T) {
			world, _ := requiredIfWorld(nullability.trigger, nullability.required_)
			table := validation.PlanRulePhysicalEnforcement(world)
			rendered := validation.RenderRuleConstraintSQL(table)
			for _, statement := range rendered.Statements {
				if statement.Rule == "sales.order_line.discount_reason_required" {
					t.Fatalf("a required-if rule was rendered as %q; an implication is not a uniqueness constraint",
						statement.Statement)
				}
			}
			// The plan must still be reported somewhere: either as enforced or
			// among the skipped entries with its status.
			found := false
			for _, plan := range table.Plans {
				if plan.Kind == string(semantic.ValidationRequiredIf) {
					found = true
				}
			}
			if !found {
				t.Fatalf("the required-if rule disappeared from the plan: %+v", table.Plans)
			}
		})
	}
}
