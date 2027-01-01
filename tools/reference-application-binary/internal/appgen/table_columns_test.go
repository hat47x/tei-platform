package appgen

import (
	"reflect"
	"testing"
)

// The expected lists are written here from the SQL, not read back from a
// database: the declaration is what the comparison holds a schema to.
func TestTableColumnsCreatedByReadsDeclaredColumns(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		want []TableColumns
	}{
		{
			name: "two tables with constraints",
			sql: `CREATE TABLE IF NOT EXISTS orders (
				id TEXT PRIMARY KEY,
				note TEXT,
				CONSTRAINT orders_note CHECK (note IS NOT NULL)
			);
			CREATE TABLE order_line (
				id TEXT,
				order_id TEXT REFERENCES orders (id),
				UNIQUE (id, order_id)
			);`,
			want: []TableColumns{
				{Table: "orders", Columns: []string{"id", "note"}},
				{Table: "order_line", Columns: []string{"id", "order_id"}},
			},
		},
		{
			name: "quoted and schema-qualified names",
			sql:  `CREATE TABLE public."orders" ("order_id" INTEGER, "amount" NUMERIC(10, 2), PRIMARY KEY ("order_id"))`,
			want: []TableColumns{{Table: "orders", Columns: []string{"order_id", "amount"}}},
		},
		{
			name: "both the schema and the table quoted, and a dot inside a name",
			sql:  `CREATE TABLE "main"."orders" ("id" TEXT); CREATE TABLE IF NOT EXISTS main . lines (id TEXT); CREATE TABLE "a.b" (id TEXT)`,
			want: []TableColumns{{Table: "orders", Columns: []string{"id"}}, {Table: "lines", Columns: []string{"id"}}, {Table: "a.b", Columns: []string{"id"}}},
		},
		{
			name: "a column type with parentheses keeps its segment",
			sql:  `CREATE TABLE metrics (id TEXT, value NUMERIC(12, 4), recorded_at TEXT)`,
			want: []TableColumns{{Table: "metrics", Columns: []string{"id", "value", "recorded_at"}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := tableColumnsCreatedBy(c.sql); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("columns = %#v, want %#v", got, c.want)
			}
			var tables []string
			for _, want := range c.want {
				tables = append(tables, want.Table)
			}
			if got := tablesCreatedBy(c.sql); !reflect.DeepEqual(got, tables) {
				t.Fatalf("tables = %#v, want %#v", got, tables)
			}
		})
	}
}

// SQL the reader cannot parse into columns contributes nothing: the comparison
// must not demand a column the declaration did not clearly state.
func TestTableColumnsCreatedByLeavesUnreadableBodiesEmpty(t *testing.T) {
	if got := tableColumnsCreatedBy(`CREATE TABLE x LIKE y`); len(got) != 0 {
		t.Fatalf("a body-less CREATE TABLE produced %#v", got)
	}
	if got := tableColumnsCreatedBy(`CREATE TABLE x ()`); len(got) != 0 {
		t.Fatalf("an empty body produced %#v", got)
	}
}

// A verify step's declaration decides which check the generated migrate runs:
// a counted check carries the number, the violation-rows form carries none.
func TestExpectedRowsOfKeepsTheTwoDeclarationsApart(t *testing.T) {
	cases := []struct {
		declaration string
		count       int64
		expect      bool
		violations  bool
	}{
		{declaration: "", violations: false},
		{declaration: "violations", violations: true},
		{declaration: "expect 0", count: 0, expect: true},
		{declaration: "expect 3", count: 3, expect: true},
		{declaration: "expect -1", violations: false},
		{declaration: "expect 3 violations", violations: false},
	}
	for _, c := range cases {
		count, expect, violations := expectedRowsOf(c.declaration)
		if count != c.count || expect != c.expect || violations != c.violations {
			t.Fatalf("declaration %q parsed as count=%d expect=%v violations=%v, want %d/%v/%v",
				c.declaration, count, expect, violations, c.count, c.expect, c.violations)
		}
	}
}
