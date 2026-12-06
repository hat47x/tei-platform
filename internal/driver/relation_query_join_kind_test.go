package driver

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/query"
	"tei/internal/semantic"
)

// A Relation Query's join kind is written into the generated statement as
// text, between the table name and the JOIN keyword. Before this guard the
// declared string was passed through unchanged, so a declaration could put
// arbitrary SQL where a join keyword belongs: the value travelled from the
// query declaration into the statement with no check that it was a join kind
// at all.
//
// The expectations below are written from what a join kind must be: one of the
// four keywords the SQL standard names for a two-table join. A value outside
// that set is refused, and the refusal names the step it appeared in. The
// statement is never built from it.

// joinKindFixture is the smallest resolved query that reaches the join builder:
// one root table and one relation step, with no join table.
func joinKindFixture(kind string) (RelationQuerySQL, []persistence.Mapping) {
	step := query.RelationStep{Relation: "sales.order.customer", JoinKind: kind, Alias: "cust"}
	resolved := query.ResolvedRelationQuery{
		Query: query.RelationQuery{
			ID:          "order_entry.order_with_customer",
			Application: "order_entry",
			Datasource:  "master",
			Root:        "sales.order",
			Relations:   []query.RelationStep{step},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "id", Attribute: "sales.order.order_id"},
				{Column: "name", Attribute: "customer.customer.name"},
			},
		},
		RootData: semantic.Data{ID: "sales.order"},
		Steps: []query.ResolvedRelationStep{{
			Step:     step,
			Relation: semantic.Relation{ID: "sales.order.customer", Keys: []semantic.RelationKey{{SourceAttribute: "sales.order.customer_id", TargetAttribute: "customer.customer.customer_id"}}},
			Source:   semantic.Data{ID: "sales.order"},
			Target:   semantic.Data{ID: "customer.customer"},
		}},
	}
	mappings := []persistence.Mapping{
		{
			SemanticData: "sales.order",
			Table:        "orders",
			Columns: []persistence.ColumnMapping{
				{Attribute: "sales.order.order_id", Column: "id"},
				{Attribute: "sales.order.customer_id", Column: "customer_id"},
			},
		},
		{
			SemanticData: "customer.customer",
			Table:        "customers",
			Columns: []persistence.ColumnMapping{
				{Attribute: "customer.customer.customer_id", Column: "id"},
				{Attribute: "customer.customer.name", Column: "name"},
			},
		},
	}
	return RelationQuerySQL{Dialect: newFakeDialect(), Resolved: resolved, Mappings: mappings}, mappings
}

// TestRelationQueryRefusesAJoinKindThatIsNotAJoinKeyword fixes the closed set.
// Each of these values would have been copied into the statement before the
// guard; none of them is a join kind, so none may reach SQL generation.
func TestRelationQueryRefusesAJoinKindThatIsNotAJoinKeyword(t *testing.T) {
	for _, declared := range []string{
		// An injection attempt: the value ends the join clause and starts a
		// second statement.
		"LEFT JOIN customers ON true; DROP TABLE orders; --",
		// A nearby keyword that is not a join kind.
		"NATURAL",
		"CROSS",
		// A misspelling of a real kind.
		"LEFT OJTER",
		"INER",
		// The keyword with a fragment appended.
		"LEFT JOIN",
	} {
		t.Run(declared, func(t *testing.T) {
			builder, _ := joinKindFixture(declared)
			sql, err := builder.BuildSelect()
			if err == nil {
				t.Fatalf("join kind %q was accepted and produced %q", declared, sql.Statement)
			}
			if sql.Statement != "" {
				t.Fatalf("a refused join kind still produced a statement: %q", sql.Statement)
			}
			if !strings.Contains(err.Error(), "not one of INNER, LEFT, RIGHT or FULL") {
				t.Fatalf("the refusal does not name the accepted set: %v", err)
			}
			if !strings.Contains(err.Error(), "step 0") {
				t.Fatalf("the refusal does not name the step: %v", err)
			}
		})
	}
}

// TestRelationQueryAcceptsTheFourJoinKinds fixes the other half: every kind in
// the closed set is emitted as the SQL keyword it names, and the spelling the
// author wrote does not change the keyword.
func TestRelationQueryAcceptsTheFourJoinKinds(t *testing.T) {
	for _, tc := range []struct {
		declared string
		want     string
	}{
		{declared: "INNER", want: "INNER JOIN"},
		{declared: "LEFT", want: "LEFT JOIN"},
		{declared: "RIGHT", want: "RIGHT JOIN"},
		{declared: "FULL", want: "FULL JOIN"},
		// The kind is a keyword, so its case does not carry meaning.
		{declared: "inner", want: "INNER JOIN"},
		{declared: " left ", want: "LEFT JOIN"},
		// A step that states no kind joins with a left join, because a
		// traversal must not drop the parent row when the related row is
		// absent.
		{declared: "", want: "LEFT JOIN"},
	} {
		t.Run(tc.declared, func(t *testing.T) {
			builder, _ := joinKindFixture(tc.declared)
			sql, err := builder.BuildSelect()
			if err != nil {
				t.Fatalf("join kind %q was refused: %v", tc.declared, err)
			}
			if !strings.Contains(sql.Statement, tc.want) {
				t.Fatalf("statement %q does not contain %q", sql.Statement, tc.want)
			}
		})
	}
}
