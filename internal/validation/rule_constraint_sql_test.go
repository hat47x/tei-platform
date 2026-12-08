package validation_test

import (
	"strings"
	"testing"

	"tei/internal/validation"
)

// TestRuleConstraintSqlRendersOnlyProposals fixes the rendering boundary: a
// proposed plan becomes one statement, and an enforced or blocked plan never does.
// A blocked plan with a statement would look safe, which is the failure this test
// prevents.
func TestRuleConstraintSqlRendersOnlyProposals(t *testing.T) {
	rendered := validation.RenderRuleConstraintSQL(validation.PlanRulePhysicalEnforcement(enforcementWorld()))
	if rendered.SchemaVersion != "tei.validation.rule-constraint-sql/v0" {
		t.Fatalf("schemaVersion=%q", rendered.SchemaVersion)
	}
	if rendered.Effect != "read-only" {
		t.Fatalf("effect=%q", rendered.Effect)
	}
	if len(rendered.Statements) != 1 {
		t.Fatalf("statements=%+v", rendered.Statements)
	}
	statement := rendered.Statements[0]
	if statement.Rule != "sales.order.lines.line_number_unique" {
		t.Fatalf("rule=%q", statement.Rule)
	}
	if !strings.HasPrefix(statement.Statement, "ALTER TABLE ") ||
		!strings.Contains(statement.Statement, "ADD CONSTRAINT ") ||
		!strings.Contains(statement.Statement, "UNIQUE (") {
		t.Fatalf("statement=%q", statement.Statement)
	}
	// The identity in the statement is quoted, so a column needing quotes still
	// produces the intended statement.
	if !strings.Contains(statement.Statement, `"line_number"`) {
		t.Fatalf("the column is not quoted: %q", statement.Statement)
	}
	if statement.Why == "" {
		t.Fatalf("the statement carries no reason")
	}

	// A blocked plan must not be rendered.
	if got := renderWithStatus(t, "blocked"); len(got.Statements) != 0 || len(got.Skipped) != 1 {
		t.Fatalf("a blocked plan was rendered: %+v", got)
	}
	// An enforced plan must not be rendered either.
	if got := renderWithStatus(t, "enforced"); len(got.Statements) != 0 || len(got.Skipped) != 1 {
		t.Fatalf("an enforced plan was rendered: %+v", got)
	}
}

// TestRuleConstraintSqlRefusesAnUnnamedProposal fixes the fail-closed side: a plan
// marked proposed but missing the name, columns or table produces no statement.
func TestRuleConstraintSqlRefusesAnUnnamedProposal(t *testing.T) {
	table := validation.RuleConstraintPlanTable{
		Plans: []validation.RuleConstraintPlan{{
			Rule: "sales.order.lines.line_number_unique",
			Kind: "relation-unique",
			// Status says proposed, but the name and table are missing.
			Status: "proposed",
		}},
	}
	rendered := validation.RenderRuleConstraintSQL(table)
	if len(rendered.Statements) != 0 {
		t.Fatalf("an unnameable proposal was rendered: %+v", rendered.Statements)
	}
	if len(rendered.Skipped) != 1 || rendered.Skipped[0].Status != "blocked" {
		t.Fatalf("the unnameable proposal was not blocked: %+v", rendered.Skipped)
	}
}

// renderWithStatus builds a one-plan table with the given status and renders it.
func renderWithStatus(t *testing.T, status string) validation.RuleConstraintSQL {
	t.Helper()
	table := validation.RuleConstraintPlanTable{
		Plans: []validation.RuleConstraintPlan{{
			Rule:          "sales.order.lines.line_number_unique",
			Kind:          "relation-unique",
			Database:      "sales_core",
			Mapping:       "sales_core.order_line",
			Table:         "public.order_lines",
			Columns:       []string{"line_number"},
			Status:        status,
			SuggestedName: "uq_order_lines_line_number",
			Reason:        "test fixture",
		}},
	}
	return validation.RenderRuleConstraintSQL(table)
}
