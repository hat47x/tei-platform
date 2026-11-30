package standard

import (
	"strings"
	"testing"
)

func TestParseSetTailBelongsToWholeExpression(t *testing.T) {
	cases := []struct {
		name string
		op   string
		tail string
		want string
	}{
		{"union-sort", "UNION ALL", "ORDER BY id DESC", "ORDER BY id DESC"},
		{"union-limit", "UNION", "LIMIT 2 OFFSET 1", "LIMIT 2 OFFSET 1"},
		{"intersect-sort-limit", "INTERSECT", "ORDER BY id LIMIT 2", "ORDER BY id ASC LIMIT 2"},
		{"except-sort-limit", "EXCEPT", "ORDER BY id DESC LIMIT 1", "ORDER BY id DESC LIMIT 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "SELECT id FROM a " + tc.op + " SELECT id FROM b "
			q, ds := ParseSQLToStandard(prefix+tc.tail, "sqlite")
			if q == nil || len(ds) != 0 {
				t.Fatalf("parse: %v", ds)
			}
			var set *Union
			for _, n := range q.Nodes {
				if u, ok := n.(*Union); ok {
					set = u
				}
			}
			if set == nil {
				t.Fatal("no set node")
			}
			if set.All != strings.Contains(tc.op, "ALL") {
				t.Fatalf("set ALL: %v", set.All)
			}
			for _, id := range []string{set.Left, set.Right} {
				for _, n := range reachableNodes(q.Nodes, id) {
					switch n.(type) {
					case *Sort, *Limit:
						t.Fatal("query tail leaked into a set operand")
					}
				}
			}
			root := set.NodeID
			for _, n := range q.Nodes {
				switch v := n.(type) {
				case *Sort:
					if v.Input != root {
						t.Fatalf("sort input=%q, want %q", v.Input, root)
					}
					root = v.NodeID
				case *Limit:
					if v.Input != root {
						t.Fatalf("limit input=%q, want %q", v.Input, root)
					}
					root = v.NodeID
				}
			}
			if q.Root != root || root == set.NodeID {
				t.Fatalf("root=%q, want outer tail %q", q.Root, root)
			}
			got, ds := StandardToSQL(q)
			if len(ds) != 0 || got != prefix+tc.want {
				t.Fatalf("SQL=%q, diagnostics=%v; want %q", got, ds, prefix+tc.want)
			}
		})
	}
}

func TestParseOrdinarySelectTailStillPreserved(t *testing.T) {
	const sql = "SELECT id FROM a ORDER BY id ASC LIMIT 2 OFFSET 1"
	q, ds := ParseSQLToStandard(sql, "sqlite")
	if q == nil || len(ds) != 0 {
		t.Fatalf("parse: %v", ds)
	}
	got, ds := StandardToSQL(q)
	if got != sql || len(ds) != 0 {
		t.Fatalf("SQL=%q diagnostics=%v", got, ds)
	}
}

func TestParseRefusesMisplacedOrIncompleteSetTail(t *testing.T) {
	for _, sql := range []string{
		"SELECT id FROM a ORDER BY id UNION ALL SELECT id FROM b",
		"SELECT id FROM a LIMIT 1 UNION ALL SELECT id FROM b",
		"SELECT id FROM a UNION ALL SELECT id FROM b ORDER",
		"SELECT id FROM a UNION ALL SELECT id FROM b LIMIT 1 OFFSET",
	} {
		t.Run(sql, func(t *testing.T) {
			q, ds := ParseSQLToStandard(sql, "sqlite")
			if q == nil || len(ds) == 0 {
				t.Fatalf("expected parse refusal, got %v", ds)
			}
			if len(q.Nodes) != 1 {
				t.Fatalf("expected opaque source, got %v", q.Nodes)
			}
			opaque, ok := q.Nodes[0].(*Opaque)
			if !ok || opaque.SQL != sql {
				t.Fatal("original SQL was not preserved")
			}
			got, ds := StandardToSQL(q)
			if got != "" || len(ds) == 0 {
				t.Fatalf("unexpected regeneration: %q, %v", got, ds)
			}
		})
	}
}
