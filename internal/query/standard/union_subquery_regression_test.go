package standard

import (
	"reflect"
	"testing"
)

func TestUnionBranchKeepsDerivedTable(t *testing.T) {
	// The inner scan deliberately reuses an outer node ID. A query scope
	// owns its own nodes; traversing the inner ID in the outer graph is wrong.
	inner := &StandardQuery{Root: "ip", Nodes: []Node{
		&Scan{ID: "b", Source: "a"},
		&Project{NodeID: "ip", Input: "b", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
	}}
	nodes := []Node{
		&Subquery{ID: "sq", Query: inner, Alias: "d"},
		&Scan{ID: "d", SourceKind: "subquery", SubqueryID: "sq", Alias: "d"},
		&Project{NodeID: "p", Input: "d", Items: []ProjectItem{{Expr: &Column{Qualifier: "d", Name: "id"}}}},
		&Scan{ID: "b", Source: "b"},
		&Project{NodeID: "q", Input: "b", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
		&Union{NodeID: "u", Kind: "union", All: true, Left: "p", Right: "q"},
	}
	if got := reachableNodes(nodes, "p"); !reflect.DeepEqual(got, nodes[:3]) {
		t.Errorf("left branch: got %d nodes, want the three nodes in its own scope", len(got))
	}
	q := &StandardQuery{Dialect: "sqlite", Root: "u", Nodes: nodes}
	want := "SELECT d.id FROM (SELECT id FROM a) AS d UNION ALL SELECT id FROM b"
	if got, diags := StandardToSQL(q); got != want || len(diags) != 0 {
		t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, diags, want)
	}
}

func TestUnionBranchesKeepSeparateDerivedTables(t *testing.T) {
	makeInner := func(table string) *StandardQuery {
		return &StandardQuery{Root: "p", Nodes: []Node{
			&Scan{ID: "s", Source: table},
			&Project{NodeID: "p", Input: "s", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
		}}
	}
	q := &StandardQuery{Dialect: "sqlite", Root: "u", Nodes: []Node{
		&Subquery{ID: "left", Query: makeInner("a"), Alias: "d"},
		&Scan{ID: "l", SourceKind: "subquery", SubqueryID: "left", Alias: "d"},
		&Project{NodeID: "lp", Input: "l", Items: []ProjectItem{{Expr: &Column{Qualifier: "d", Name: "id"}}}},
		&Subquery{ID: "right", Query: makeInner("b"), Alias: "d"},
		&Scan{ID: "r", SourceKind: "subquery", SubqueryID: "right", Alias: "d"},
		&Project{NodeID: "rp", Input: "r", Items: []ProjectItem{{Expr: &Column{Qualifier: "d", Name: "id"}}}},
		&Union{NodeID: "u", Kind: "union", All: true, Left: "lp", Right: "rp"},
	}}
	want := "SELECT d.id FROM (SELECT id FROM a) AS d UNION ALL SELECT d.id FROM (SELECT id FROM b) AS d"
	if got, diags := StandardToSQL(q); got != want || len(diags) != 0 {
		t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, diags, want)
	}
}
