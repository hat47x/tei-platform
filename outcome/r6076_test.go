package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// #6076: one older binary, built once, against databases newer versions changed.
func TestReview6076OlderBinary(t *testing.T) {
	const query = "SELECT o.order_id, o.customer_id, o.ordered_at, o.status, o.total_amount FROM orders AS o WHERE o.ordered_at >= :from ORDER BY o.ordered_at DESC\n"
	const create = `CREATE TABLE orders (order_id INTEGER PRIMARY KEY, customer_id INTEGER, ordered_at TEXT, status TEXT, total_amount INTEGER, note TEXT);`
	workspace := func(later string) string {
		ws := l5SQLiteWorkspace(t)
		os.WriteFile(filepath.Join(ws, "applications", "order-entry", "queries", "recent_orders.sql"), []byte(query), 0o644)
		m := filepath.Join(ws, "databases", "sales-core", "migrations")
		l5WriteMigration(t, m, l5MigrationID, create)
		if later != "" {
			l5WriteMigration(t, m, "20261211_002", later)
		}
		return ws
	}
	sum := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(b))[:16]
	}
	old := l5Build(t, workspace(""))
	first := sum(old)
	t.Logf("SAYS built | old binary=%s create=%x query=%x", first, sha256.Sum256([]byte(create)), sha256.Sum256([]byte(query)))
	for _, c := range []struct{ name, later, data string }{
		{"no newer version", "", ""},
		{"1 read column dropped", `ALTER TABLE orders DROP COLUMN status;`, ""},
		{"2 unread column dropped", `ALTER TABLE orders DROP COLUMN note;`, ""},
		{"3 same shape, new value", "", `UPDATE orders SET status = 'held'`},
	} {
		dsn := filepath.Join(t.TempDir(), "app.db")
		say := func(step, bin string, args ...string) {
			out, err := l5Run(t, bin, dsn, args...)
			t.Logf("SAYS %s | %s | ok=%v | %s", c.name, step, err == nil, strings.Join(strings.Fields(out), " "))
		}
		say("old migrate", old, "migrate")
		l5Exec(t, dsn, "INSERT INTO orders VALUES (1, 1, '2026-12-29', 'open', 10, 'n')")
		if c.later != "" {
			say("new migrate", l5Build(t, workspace(c.later)), "migrate", "--allow-destructive", "20261211_002")
		}
		if c.data != "" {
			l5Exec(t, dsn, c.data)
		}
		say("old query", old, "query", "order_entry.recent_orders", "10", "2026-01-01")
		say("old migrate again", old, "migrate")
	}
	// 4: the database cannot be observed, so nothing about it can be said.
	for _, c := range []struct{ name, dsn string }{
		{"4a a database never migrated", filepath.Join(t.TempDir(), "empty.db")},
		{"4b a path that cannot be opened", filepath.Join(t.TempDir(), "missing", "app.db")},
	} {
		out, err := l5Run(t, old, c.dsn, "query", "order_entry.recent_orders", "10", "2026-01-01")
		t.Logf("SAYS %s | old query | ok=%v | %s", c.name, err == nil, strings.Join(strings.Fields(out), " "))
	}
	t.Logf("SAYS after | old binary=%s same=%v", sum(old), sum(old) == first)
}
