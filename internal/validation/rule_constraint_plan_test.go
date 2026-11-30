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
