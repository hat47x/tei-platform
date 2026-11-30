package standard

import "testing"

func TestSetCompositionDoesNotFlattenUnsupportedGrouping(t *testing.T) {
	for _, tc := range []struct {
		name  string
		alter func(*StandardQuery)
	}{
		{"mixed-left", func(q *StandardQuery) {
			q.Nodes = append(q.Nodes, &Union{NodeID: "v", Kind: "intersect", Left: "u", Right: "r"})
		}},
		{"right-nested", func(q *StandardQuery) {
			q.Nodes[4].(*Union).All = false
			q.Nodes[4].(*Union).Kind = "except"
			q.Nodes = append(q.Nodes, &Union{NodeID: "v", Kind: "except", Left: "r", Right: "u"})
		}},
		{"operand-local-limit", func(q *StandardQuery) {
			q.Nodes = append(q.Nodes, &Limit{NodeID: "inner", Input: "r", Limit: "1"}, &Union{NodeID: "v", Left: "u", Right: "inner", All: true})
		}},
		{"unknown-operator", func(q *StandardQuery) {
			q.Nodes = append(q.Nodes, &Union{NodeID: "v", Kind: "unknown", Left: "u", Right: "r"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := compoundTailFixture()
			q.Nodes = append(q.Nodes, &Scan{ID: "c", Source: "c"}, &Project{NodeID: "r", Input: "c", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}})
			tc.alter(q)
			q.Root = "v"
			got, diags := StandardToSQL(q)
			if got != "" || len(diags) != 1 || diags[0].Code != "UNSUPPORTED_SET_COMPOSITION" || diags[0].Severity != SeverityUnsupported {
				t.Fatalf("SQL=%q, diagnostics=%v; want UNSUPPORTED_SET_COMPOSITION", got, diags)
			}
		})
	}
}

func TestSetCompositionPreservesLeftUnionChain(t *testing.T) {
	q := compoundTailFixture()
	q.Nodes = append(q.Nodes, &Scan{ID: "c", Source: "c"}, &Project{NodeID: "r", Input: "c", Items: []ProjectItem{{Expr: &Column{Name: "id"}}}}, &Union{NodeID: "v", Kind: "union", Left: "u", Right: "r", All: true})
	q.Root = "v"
	const want = "SELECT id FROM a UNION ALL SELECT id FROM b UNION ALL SELECT id FROM c"
	if got, diags := StandardToSQL(q); got != want || len(diags) != 0 {
		t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, diags, want)
	}
}

func TestParseMixedSetCompositionKeepsNativeSource(t *testing.T) {
	const src = "SELECT id FROM a UNION SELECT id FROM b INTERSECT SELECT id FROM c"
	for _, dialect := range []string{"postgres", "sqlite"} {
		t.Run(dialect, func(t *testing.T) {
			q, diags := ParseSQLToStandard(src, dialect)
			if q == nil || len(diags) == 0 || len(q.Nodes) != 1 {
				t.Fatalf("query=%v diagnostics=%v; want Opaque", q, diags)
			}
			o, ok := q.Nodes[0].(*Opaque)
			if !ok || o.SQL != src {
				t.Fatalf("native source was not preserved: %v", q.Nodes)
			}
			if got, d := StandardToSQL(q); got != "" || len(d) != 1 || d[0].Code != "OPAQUE_QUERY_UNSUPPORTED" {
				t.Fatalf("SQL=%q diagnostics=%v; want Opaque refusal", got, d)
			}
		})
	}
}
