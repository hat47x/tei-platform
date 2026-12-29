package standard

import "testing"

func TestCheckOrderNulls(t *testing.T) {
	notNull := func(_ *StandardQuery, c Column) bool { return c.Name == "id" || c.Name == "code" }
	for _, tc := range []struct {
		name, sql string
		want      int
	}{
		{"required key needs no placement", "SELECT id FROM t ORDER BY id", 0},
		{"nullable key without placement", "SELECT id FROM t ORDER BY note", 1},
		{"nullable key with placement", "SELECT id FROM t ORDER BY note DESC NULLS LAST", 0},
		{"expression is nullable", "SELECT id FROM t ORDER BY lower(code)", 1},
		{"one of two keys", "SELECT id FROM t ORDER BY code, note", 1},
		{"alias of a nullable column", "SELECT note AS id FROM t ORDER BY id", 1},
		{"position of a required column", "SELECT id, note FROM t ORDER BY 1", 0},
		{"position of a nullable column", "SELECT id, note FROM t ORDER BY 2", 1},
		{"compound query", "SELECT id FROM t UNION SELECT note FROM t ORDER BY id", 1},
		{"subquery sort", "SELECT id FROM (SELECT id, note FROM t ORDER BY note) AS s", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, diags := ParseSQLToStandard(tc.sql, "")
			if len(diags) != 0 {
				t.Fatalf("parse: %+v", diags)
			}
			got := CheckOrderNulls(q, notNull)
			if len(got) != tc.want {
				t.Fatalf("diagnostics = %+v, want %d", got, tc.want)
			}
			for _, d := range got {
				if d.Code != "ORDER_NULLS_UNSPECIFIED" || d.Severity != SeverityError || d.Span == (SourceSpan{}) {
					t.Fatalf("diagnostic = %+v", d)
				}
			}
		})
	}
}

func TestCheckOrderNullsPointsAtTheKey(t *testing.T) {
	const sql = "SELECT id FROM t ORDER BY id, note"
	q, _ := ParseSQLToStandard(sql, "")
	got := CheckOrderNulls(q, func(_ *StandardQuery, c Column) bool { return c.Name == "id" })
	if len(got) != 1 || sql[got[0].Span.Start:got[0].Span.End] != "note" {
		t.Fatalf("diagnostics = %+v", got)
	}
}
