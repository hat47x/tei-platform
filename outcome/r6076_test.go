package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #6076: an older binary against a database a newer Source has migrated.
func TestReview6076OlderBinary(t *testing.T) {
	workspace := func(later string) string {
		ws := l5SQLiteWorkspace(t)
		os.WriteFile(filepath.Join(ws, "applications", "order-entry", "queries", "recent_orders.sql"), []byte("SELECT o.order_id, o.customer_id, o.ordered_at, o.status, o.total_amount FROM orders AS o WHERE o.ordered_at >= :from ORDER BY o.ordered_at DESC\n"), 0o644)
		m := filepath.Join(ws, "databases", "sales-core", "migrations")
		l5WriteMigration(t, m, l5MigrationID, `CREATE TABLE orders (order_id INTEGER PRIMARY KEY, customer_id INTEGER, ordered_at TEXT, status TEXT, total_amount INTEGER);`)
		if later != "" {
			l5WriteMigration(t, m, "20261211_002", later)
		}
		return ws
	}
	old := l5Build(t, workspace(""))
	for _, c := range []struct{ name, later, data string }{
		{"no newer version", "", ""},
		{"new value, columns kept", `ALTER TABLE orders ADD COLUMN note TEXT;`, `UPDATE orders SET status = 'held'`},
		{"column renamed", `ALTER TABLE orders RENAME COLUMN total_amount TO total;`, ""},
	} {
		dsn := filepath.Join(t.TempDir(), "app.db")
		say := func(step, bin string, args ...string) {
			out, err := l5Run(t, bin, dsn, args...)
			t.Logf("SAYS %s | %s | ok=%v | %s", c.name, step, err == nil, strings.Join(strings.Fields(out), " "))
		}
		say("old migrate", old, "migrate")
		l5Exec(t, dsn, "INSERT INTO orders VALUES (1, 1, '2026-12-29', 'open', 10)")
		if c.later != "" {
			say("new migrate", l5Build(t, workspace(c.later)), "migrate", "--allow-destructive", "20261211_002")
		}
		if c.data != "" {
			l5Exec(t, dsn, c.data)
		}
		say("old query", old, "query", "order_entry.recent_orders", "2026-01-01")
		say("old migrate again", old, "migrate")
	}
}
