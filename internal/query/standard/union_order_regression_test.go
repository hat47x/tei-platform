package standard

import (
	"reflect"
	"testing"
)

func TestReachableNodesPreservesInputOrder(t *testing.T) {
	nodes := []Node{
		&Scan{ID: "a", Source: "a"},
		&Scan{ID: "b", Source: "b"},
		&Join{NodeID: "j", Left: "a", Right: "b"},
		&Scan{ID: "unrelated", Source: "unrelated"},
		&Project{NodeID: "p", Input: "j"},
	}
	want := []Node{nodes[0], nodes[1], nodes[2], nodes[4]}
	for i := 0; i < 256; i++ {
		if got := reachableNodes(nodes, "p"); !reflect.DeepEqual(got, want) {
			t.Fatalf("iteration %d: unexpected branch order: %v", i, got)
		}
	}
}

func TestUnionJoinBranchStableSQL(t *testing.T) {
	q := &StandardQuery{Dialect: "sqlite", Root: "u", Nodes: []Node{
		&Scan{ID: "a", Source: "a"}, &Scan{ID: "b", Source: "b"},
		&Join{NodeID: "j", Kind: "left", Left: "a", Right: "b", Condition: &BinaryOp{Op: "=", Left: &Column{Qualifier: "a", Name: "id"}, Right: &Column{Qualifier: "b", Name: "id"}}},
		&Project{NodeID: "p", Input: "j", Items: []ProjectItem{{Expr: &Column{Qualifier: "a", Name: "id"}}, {Expr: &Column{Qualifier: "b", Name: "id"}}}},
		&Scan{ID: "c", Source: "c"}, &Project{NodeID: "q", Input: "c", Items: []ProjectItem{{Expr: &Column{Qualifier: "c", Name: "id"}}, {Expr: &Literal{Kind: "null"}}}},
		&Union{NodeID: "u", Kind: "union", All: true, Left: "p", Right: "q"},
	}}
	const want = "SELECT a.id, b.id FROM a LEFT JOIN b ON (a.id = b.id) UNION ALL SELECT c.id, NULL FROM c"
	for i := 0; i < 256; i++ {
		got, diags := StandardToSQL(q)
		if len(diags) > 0 || got != want {
			t.Fatalf("iteration %d: SQL=%q, diagnostics=%v; want %q", i, got, diags, want)
		}
	}
}
