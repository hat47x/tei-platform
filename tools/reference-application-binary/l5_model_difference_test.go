package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// The versions run in an empty database when the application is generated. What
// they leave must be what the model states, or the first business query of the
// deployed application would be the one to find out.
func TestL5GenerationRefusesVersionsThatMissTheModel(t *testing.T) {
	const order = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.external_id -> external_id storage varchar optional

    primary-key sales.order.order_id
    index orders_external_idx on sales.order.external_id
}
`
	const line = `persist sales_core.order_line {
    database sales_core
    semantic sales.order_line
    table order_lines

    column sales.order_line.order_line_id -> order_line_id storage int64 required
    column sales.order_line.line_number -> line_number storage int64 required

    primary-key sales.order_line.order_line_id
    foreign-key order_lines_order_fk {
        source sales.order_line.line_number
        references sales_core.order
        target sales.order.order_id
    }
}
`
	const (
		orders = `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY, external_id TEXT);`
		index  = `CREATE INDEX orders_external_idx ON orders (external_id);`
		lines  = `CREATE TABLE order_lines (order_line_id INTEGER NOT NULL PRIMARY KEY, line_number INTEGER NOT NULL REFERENCES orders (order_id));`
	)
	for _, tc := range []struct {
		name, first, second string
		want                []string // in the error; none means the generation goes on
		notCompared         string
	}{
		{name: "the versions make the model", first: orders, second: index + lines},
		{name: "a later version corrects an earlier one", first: `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY);`, second: `ALTER TABLE orders ADD COLUMN external_id TEXT;` + index + lines},
		{name: "a table the model does not name", first: orders + index + lines, second: `CREATE TABLE note (body TEXT);`},
		{name: "a table no version makes", first: orders, second: index, want: []string{"create-table main.order_lines"}},
		{name: "a column no version makes", first: `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY);`, second: lines, want: []string{"add-column main.orders.external_id: TEXT", "add-index main.orders orders_external_idx"}},
		{name: "another type", first: strings.Replace(orders, "external_id TEXT", "external_id INTEGER", 1), second: index + lines, want: []string{"alter-column main.orders.external_id: INTEGER, the model states TEXT"}},
		{name: "a column that takes no NULL", first: strings.Replace(orders, "external_id TEXT", "external_id TEXT NOT NULL", 1), second: index + lines, want: []string{"external_id: TEXT NOT NULL, the model states TEXT"}},
		{name: "another primary key", first: `CREATE TABLE orders (order_id INTEGER NOT NULL UNIQUE, external_id TEXT NOT NULL PRIMARY KEY);`, second: index + lines, want: []string{"change-primary-key main.orders: (external_id), the model states (order_id)"}},
		{name: "a missing index", first: orders, second: lines, want: []string{"add-index main.orders orders_external_idx"}},
		{name: "a missing foreign key", first: orders, second: index + strings.Replace(lines, " REFERENCES orders (order_id)", "", 1), want: []string{"add-foreign-key main.order_lines (line_number) to orders (order_id)"}},
		{name: "a version that does not run", first: orders, second: `CREATE TABLE orders (order_id INTEGER);`, notCompared: "20261211_002 did not run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := l5SQLiteWorkspace(t)
			database := filepath.Join(ws, "databases", "sales-core")
			if err := os.Mkdir(filepath.Join(database, "persistence"), 0o755); err != nil {
				t.Fatal(err)
			}
			for name, source := range map[string]string{"order.tei": order, "order-line.tei": line} {
				if err := os.WriteFile(filepath.Join(database, "persistence", name), []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			l5WriteMigration(t, filepath.Join(database, "migrations"), l5MigrationID, tc.first)
			l5WriteMigration(t, filepath.Join(database, "migrations"), "20261211_002", tc.second)
			ctx, err := appgen.ExtractModel(ws, l5ApplicationID)
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatal(err)
				}
				if (tc.notCompared == "") != (ctx.ModelNotCompared == "") || !strings.Contains(ctx.ModelNotCompared, tc.notCompared) {
					t.Fatalf("not compared: %q, want %q", ctx.ModelNotCompared, tc.notCompared)
				}
				return
			}
			if err == nil {
				t.Fatalf("generated, want a refusal that says %q", tc.want)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("want %q, got %v", want, err)
				}
			}
		})
	}
}
