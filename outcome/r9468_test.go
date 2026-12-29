package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #9468: what the README says about a difference that is wanted.
func TestReview9468WantedIndex(t *testing.T) {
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
	workspace := func(persist, later string) string {
		ws := l5SQLiteWorkspace(t)
		db := filepath.Join(ws, "databases", "sales-core")
		os.Mkdir(filepath.Join(db, "persistence"), 0o755)
		os.WriteFile(filepath.Join(db, "persistence", "order.tei"), []byte(persist), 0o644)
		l5WriteMigration(t, filepath.Join(db, "migrations"), l5MigrationID, `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY, external_id TEXT); CREATE INDEX orders_external_idx ON orders (external_id);`)
		if later != "" {
			l5WriteMigration(t, filepath.Join(db, "migrations"), "20261211_002", later)
		}
		return ws
	}
	one := l5Build(t, workspace(order, ""))
	more := func(name string) string {
		return l5Build(t, workspace(strings.Replace(order, "\n}", "\n    index "+name+" on sales.order.external_id\n}", 1), "CREATE INDEX "+name+" ON orders (external_id);"))
	}
	for _, c := range []struct{ name, hand, model string }{{"same name", "extra", "extra"}, {"another name", "extra", "wanted"}} {
		two := more(c.model)
		path := filepath.Join(t.TempDir(), "app.db")
		say := func(step, bin string) {
			out, err := l5Run(t, bin, path, "migrate")
			dump := l5Dump(t, path)
			t.Logf("SAYS %s | %s | ok=%v history=%d | %s", c.name, step, err == nil, strings.Count(dump, "tei_migration_history row"), strings.ReplaceAll(strings.TrimSpace(out), "\n", " ; "))
		}
		say("first", one)
		l5Exec(t, path, "CREATE INDEX "+c.hand+" ON orders (external_id)")
		say("old app with the hand index", one)
		say("new version, hand index kept", two)
		l5Exec(t, path, "DROP INDEX "+c.hand)
		say("hand index dropped", two)
		say("again", two)
	}
}
