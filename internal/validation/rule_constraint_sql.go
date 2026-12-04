package validation

import (
	"fmt"
	"strings"
)

// RuleConstraintSQLSchemaVersion identifies the rendered proposal statements.
const RuleConstraintSQLSchemaVersion = "tei.validation.rule-constraint-sql/v0"

// RenderedConstraint is one proposal rendered as a statement a database owner can
// read and apply. TEI does not apply it.
type RenderedConstraint struct {
	Rule      string `json:"rule"`
	Database  string `json:"database"`
	Mapping   string `json:"mapping"`
	Statement string `json:"statement"`
	// Why is the plan's reason, carried so the statement is not separated from
	// the condition that made it safe to propose.
	Why string `json:"why"`
}

// RuleConstraintSQL is the rendered set. It is deliberately not an executable
// plan: there is no ordering, no transaction, and no provider selection here. A
// database owner reads it and decides.
type RuleConstraintSQL struct {
	SchemaVersion string               `json:"schemaVersion"`
	Effect        string               `json:"effect"`
	Statements    []RenderedConstraint `json:"statements"`
	// Skipped lists the rules a statement was not rendered for, with the plan's
	// status. An enforced rule needs no statement; a blocked rule cannot have one.
	Skipped         []RuleConstraintPlan `json:"skipped,omitempty"`
	AuthorityLimits []string             `json:"authorityLimits"`
}

// RenderRuleConstraintSQL turns the proposed plans into statements. It renders only
// proposals: an enforced rule needs nothing, and a blocked rule must not be given
// a statement that would look safe.
//
// The rendering is provider-neutral in the sense that it uses the SQL every
// supported provider accepts for a unique constraint. It does not claim to be
// portable: a provider that needs different syntax is a separate rendering.
func RenderRuleConstraintSQL(table RuleConstraintPlanTable) RuleConstraintSQL {
	out := RuleConstraintSQL{
		SchemaVersion: RuleConstraintSQLSchemaVersion,
		Effect:        "read-only",
		Statements:    []RenderedConstraint{},
		AuthorityLimits: []string{
			"the-statements-are-a-proposal-for-a-database-owner",
			"tei-does-not-apply-them-and-a-rendered-statement-is-not-evidence-of-application",
			"an-enforced-rule-has-no-statement-and-a-blocked-rule-must-not-have-one",
		},
	}
	for _, plan := range table.Plans {
		if plan.Status != "proposed" {
			out.Skipped = append(out.Skipped, plan)
			continue
		}
		if plan.SuggestedName == "" || len(plan.Columns) == 0 || plan.Table == "" {
			// A proposed plan without a name, columns or table is a defect in the
			// plan; refusing it here keeps an unnameable statement out of the
			// rendering rather than emitting a malformed one.
			plan.Status = "blocked"
			plan.Reason = "the plan is marked proposed but does not name a constraint, columns and table"
			out.Skipped = append(out.Skipped, plan)
			continue
		}
		out.Statements = append(out.Statements, RenderedConstraint{
			Rule:      string(plan.Rule),
			Database:  string(plan.Database),
			Mapping:   string(plan.Mapping),
			Statement: uniqueConstraintStatement(plan.Table, plan.SuggestedName, plan.Columns),
			Why:       plan.Reason,
		})
	}
	return out
}

// uniqueConstraintStatement renders ALTER TABLE ... ADD CONSTRAINT ... UNIQUE.
// Identifiers are quoted so a column whose name needs quoting does not produce a
// different statement than intended.
func uniqueConstraintStatement(table, name string, columns []string) string {
	quoted := make([]string, 0, len(columns))
	for _, column := range columns {
		quoted = append(quoted, quoteIdentifier(column))
	}
	return fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT %s UNIQUE (%s);",
		quoteQualified(table), quoteIdentifier(name), strings.Join(quoted, ", "))
}

// quoteQualified quotes each part of a possibly schema-qualified table name.
func quoteQualified(table string) string {
	parts := strings.Split(table, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		quoted = append(quoted, quoteIdentifier(part))
	}
	return strings.Join(quoted, ".")
}

// quoteIdentifier quotes one SQL identifier. An embedded double quote is doubled,
// which is the standard spelling.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
