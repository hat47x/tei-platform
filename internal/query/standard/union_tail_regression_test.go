package standard

import "testing"

func compoundTailFixture() *StandardQuery {
	return &StandardQuery{Dialect: "sqlite", Root: "u", Nodes: []Node{
		&Scan{ID: "a", Source: "a"},
		&Project{NodeID: "p", Input: "a", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
		&Scan{ID: "b", Source: "b"},
		&Project{NodeID: "q", Input: "b", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
		&Union{NodeID: "u", Left: "p", Right: "q", All: true},
	}}
}

func TestUnionOuterTailPreserved(t *testing.T) {
	const base = "SELECT id FROM a UNION ALL SELECT id FROM b"
	for _, tt := range []struct {
		name  string
		nodes []Node
		root  string
		want  string
	}{
		{"sort", []Node{&Sort{NodeID: "s", Input: "u", Keys: []SortKey{{Expr: &Column{Name: "id"}, Desc: true}}}}, "s", base + " ORDER BY id DESC"},
		{"limit", []Node{&Limit{NodeID: "l", Input: "u", Limit: "2", Offset: "1"}}, "l", base + " LIMIT 2 OFFSET 1"},
		{"sort-limit", []Node{&Sort{NodeID: "s", Input: "u", Keys: []SortKey{{Expr: &Column{Name: "id"}, Desc: true}}}, &Limit{NodeID: "l", Input: "s", Limit: "1"}}, "l", base + " ORDER BY id DESC LIMIT 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q := compoundTailFixture()
			q.Nodes = append(q.Nodes, tt.nodes...)
			q.Root = tt.root
			got, diags := StandardToSQL(q)
			if len(diags) != 0 || got != tt.want {
				t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, diags, tt.want)
			}
		})
	}
}

func TestUnionOuterTailRefusesAmbiguousComposition(t *testing.T) {
	for _, tt := range []struct {
		name  string
		alter func(*StandardQuery)
	}{
		{"filter", func(q *StandardQuery) {
			q.Nodes = append(q.Nodes, &Filter{NodeID: "f", Input: "u", Condition: &Literal{Kind: "bool", Value: "true"}})
			q.Root = "f"
		}},
		{"sort-after-limit", func(q *StandardQuery) {
			q.Nodes = append(q.Nodes, &Limit{NodeID: "l", Input: "u", Limit: "1"}, &Sort{NodeID: "s", Input: "l", Keys: []SortKey{{Expr: &Column{Name: "id"}}}})
			q.Root = "s"
		}},
		{"branch-limit-and-outer-limit", func(q *StandardQuery) {
			q.Nodes[4].(*Union).Right = "inner"
			q.Nodes = append(q.Nodes, &Limit{NodeID: "inner", Input: "q", Limit: "1"}, &Limit{NodeID: "outer", Input: "u", Limit: "2"})
			q.Root = "outer"
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q := compoundTailFixture()
			tt.alter(q)
			got, diags := StandardToSQL(q)
			if got != "" || len(diags) != 1 || diags[0].Code != "UNSUPPORTED_SET_TAIL" || diags[0].Severity != SeverityUnsupported {
				t.Fatalf("SQL=%q, diagnostics=%v; want explicit UNSUPPORTED_SET_TAIL", got, diags)
			}
		})
	}
}

func TestNestedUnionOuterTailRefusalPropagates(t *testing.T) {
	inner := compoundTailFixture()
	inner.Nodes = append(inner.Nodes, &Filter{NodeID: "f", Input: "u", Condition: &Literal{Kind: "bool", Value: "true"}})
	inner.Root = "f"
	for _, tt := range []struct {
		name  string
		outer *StandardQuery
	}{
		{"scalar", &StandardQuery{Root: "p", Nodes: []Node{&Scan{ID: "a", Source: "a"}, &Project{NodeID: "p", Input: "a", Items: []ProjectItem{{Expr: &SubqueryExpr{Query: inner}}}}}}},
		{"from", &StandardQuery{Root: "a", Nodes: []Node{&Subquery{ID: "sub", Query: inner}, &Scan{ID: "a", SourceKind: "subquery", SubqueryID: "sub", Alias: "x"}}}},
		{"cte", &StandardQuery{Root: "a", CTEs: []CTE{{ID: "x", Query: inner}}, Nodes: []Node{&Scan{ID: "a", Source: "x"}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, diags := StandardToSQL(tt.outer)
			if got != "" || len(diags) != 1 || diags[0].Code != "UNSUPPORTED_SET_TAIL" || diags[0].Severity != SeverityUnsupported {
				t.Fatalf("SQL=%q, diagnostics=%v; want explicit UNSUPPORTED_SET_TAIL", got, diags)
			}
		})
	}
}
