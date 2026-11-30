package standard

import "testing"

func TestSetCTEScopeEmittedOnce(t *testing.T) {
	for _, tt := range []struct {
		name string
		tail bool
		want string
	}{
		{"plain", false, "WITH x AS (SELECT id FROM a), y AS (SELECT id FROM x) SELECT id FROM x UNION ALL SELECT id FROM y"},
		{"outer-tail", true, "WITH x AS (SELECT id FROM a), y AS (SELECT id FROM x) SELECT id FROM x UNION ALL SELECT id FROM y ORDER BY id DESC LIMIT 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cte := func(source string) *StandardQuery {
				return &StandardQuery{Root: "p", Nodes: []Node{
					&Scan{ID: "s", Source: source},
					&Project{NodeID: "p", Input: "s", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}},
				}}
			}
			q := compoundTailFixture()
			q.Nodes[0].(*Scan).Source = "x"
			q.Nodes[2].(*Scan).Source = "y"
			q.CTEs = []CTE{{ID: "x", Query: cte("a")}, {ID: "y", Query: cte("x")}}
			if tt.tail {
				q.Nodes = append(q.Nodes,
					&Sort{NodeID: "s", Input: "u", Keys: []SortKey{{Expr: &Column{Name: "id"}, Desc: true}}},
					&Limit{NodeID: "l", Input: "s", Limit: "1"})
				q.Root = "l"
			}
			got, diags := StandardToSQL(q)
			if got != tt.want || len(diags) != 0 {
				t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, diags, tt.want)
			}
		})
	}
}
