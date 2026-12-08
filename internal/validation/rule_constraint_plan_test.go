package validation_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/validation"
)

// TestRuleConstraintPlanSeparatesEnforcedProposedAndBlocked fixes the read-only
// plan: enforced rules are reported, safe proposals name physical columns, and
// optional columns are blocked rather than proposed as enforcement.
func TestRuleConstraintPlanSeparatesEnforcedProposedAndBlocked(t *testing.T) {
	plan := validation.PlanRulePhysicalEnforcement(enforcementWorld())
	if plan.SchemaVersion != "tei.validation.rule-constraint-plan/v0" {
		t.Fatalf("schema version=%q", plan.SchemaVersion)
	}
	if plan.Effect != "read-only" || len(plan.Plans) != 1 {
		t.Fatalf("plan=%+v", plan)
	}
	proposal := plan.Plans[0]
	if proposal.Status != "proposed" {
		t.Fatalf("status=%q, reason=%s", proposal.Status, proposal.Reason)
	}
	if proposal.Rule != "sales.order.lines.line_number_unique" || proposal.Mapping != "sales_core.order_line" {
		t.Fatalf("proposal=%+v", proposal)
	}
	if len(proposal.Columns) != 1 || proposal.Columns[0] != "line_number" {
		t.Fatalf("columns=%+v", proposal.Columns)
	}
	if proposal.SuggestedName != "uq_order_lines_line_number" {
		t.Fatalf("suggestedName=%q", proposal.SuggestedName)
	}

	// An exact unique index is already enforced and gets no proposal.
	enforced := enforcementWorld()
	enforced.Persistence[0].Indexes = []persistence.IndexMapping{{
		Name: "line_number_unique", Attributes: []core.CanonicalID{"sales.order_line.line_number"}, Unique: true,
	}}
	got := validation.PlanRulePhysicalEnforcement(enforced).Plans[0]
	if got.Status != "enforced" || got.SuggestedName != "" {
		t.Fatalf("enforced plan=%+v", got)
	}

	// An optional column cannot enforce relational uniqueness under usual NULL
	// semantics, so the plan blocks it instead of proposing a false guarantee.
	blocked := enforcementWorld()
	for i := range blocked.Persistence[0].Columns {
		if blocked.Persistence[0].Columns[i].Attribute == "sales.order_line.line_number" {
			blocked.Persistence[0].Columns[i].Nullability = persistence.Optional
		}
	}
	got = validation.PlanRulePhysicalEnforcement(blocked).Plans[0]
	if got.Status != "blocked" || got.SuggestedName != "" || got.Reason == "" {
		t.Fatalf("blocked plan=%+v", got)
	}

	// An unmapped attribute is also blocked, with the missing attribute named.
	unmapped := enforcementWorld()
	unmapped.Semantics[0].Validations[0].Attribute = "sales.order_line.missing"
	got = validation.PlanRulePhysicalEnforcement(unmapped).Plans[0]
	if got.Status != "blocked" || got.SuggestedName != "" {
		t.Fatalf("unmapped plan=%+v", got)
	}
}

// TestRuleConstraintPlanProposesParentScopedUnique fixes #6630 (2): when the
// table keeps the parent key through Relation Storage, a proposal over the rule
// column alone would refuse the same value under two parents, which the rule
// allows. The plan leads with the parent key instead, and a constraint of that
// shape counts as enforced.
func TestRuleConstraintPlanProposesParentScopedUnique(t *testing.T) {
	world := enforcementWorld()
	world.Persistence[0].RelationStorage = []persistence.RelationStorageMapping{{
		Relation: "sales.order.lines",
		Components: []persistence.RelationStorageComponentMapping{{
			SourceAttribute: "sales.order.order_id", Column: "order_id",
			Storage: persistence.StorageInt64, Nullability: persistence.Required,
		}},
	}}
	got := validation.PlanRulePhysicalEnforcement(world).Plans[0]
	if got.Status != "proposed" {
		t.Fatalf("status=%q reason=%s", got.Status, got.Reason)
	}
	if len(got.Columns) != 2 || got.Columns[0] != "order_id" || got.Columns[1] != "line_number" {
		t.Fatalf("columns=%v; want [order_id line_number]", got.Columns)
	}
	if len(got.ScopeAttributes) != 1 || got.ScopeAttributes[0] != "sales.order.order_id" {
		t.Fatalf("scopeAttributes=%v", got.ScopeAttributes)
	}
	if got.SuggestedName != "uq_order_lines_order_id_line_number" {
		t.Fatalf("suggestedName=%q", got.SuggestedName)
	}

	world.Persistence[0].UniqueConstraints = []persistence.UniqueConstraintMapping{{
		Name: "uq", Attributes: []core.CanonicalID{"sales.order.order_id", "sales.order_line.line_number"},
	}}
	if got := validation.PlanRulePhysicalEnforcement(world).Plans[0]; got.Status != "enforced" {
		t.Fatalf("scoped constraint plan=%+v", got)
	}
}
