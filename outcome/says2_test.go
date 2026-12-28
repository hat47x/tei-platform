package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// Prints what the generation says for versions that differ from the model in one
// way each. It asserts only that the unchanged versions match.
func TestReviewWhatTheGenerationSays(t *testing.T) {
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
	o := func(from, to string) string {
		if !strings.Contains(orders, from) {
			t.Fatal(from)
		}
		return strings.Replace(orders, from, to, 1)
	}
	l := func(to string) string { return strings.Replace(lines, "REFERENCES orders (order_id)", to, 1) }
	for _, tc := range []struct{ name, first, second string }{
		{"unchanged", orders, index + lines},
		{"default", o("external_id TEXT", "external_id TEXT DEFAULT 'a'"), index + lines},
		{"default and NOT NULL", o("external_id TEXT", "external_id TEXT NOT NULL DEFAULT 'a'"), index + lines},
		{"ON UPDATE CASCADE", orders, index + l("REFERENCES orders (order_id) ON UPDATE CASCADE")},
		{"ON DELETE CASCADE", orders, index + l("REFERENCES orders (order_id) ON DELETE CASCADE")},
		{"DEFERRABLE", orders, index + l("REFERENCES orders (order_id) DEFERRABLE INITIALLY DEFERRED")},
		{"column COLLATE NOCASE", o("external_id TEXT", "external_id TEXT COLLATE NOCASE"), index + lines},
		{"STRICT", o(");", ") STRICT;"), index + lines},
		{"WITHOUT ROWID", o(");", ") WITHOUT ROWID;"), index + lines},
		{"AUTOINCREMENT", o("PRIMARY KEY", "PRIMARY KEY AUTOINCREMENT"), index + lines},
		{"generated", o("external_id TEXT", "external_id TEXT AS ('x') STORED"), index + lines},
		{"CHECK", o("external_id TEXT", "external_id TEXT CHECK (external_id <> '')"), index + lines},
		{"trigger", orders, index + lines + "CREATE TRIGGER g AFTER INSERT ON orders BEGIN DELETE FROM orders; END;"},
		{"view", orders, index + lines + "CREATE VIEW v AS SELECT * FROM orders;"},
		{"extra index", orders, index + lines + "CREATE INDEX extra ON orders (external_id, order_id);"},
		{"partial index", orders, index + lines + "CREATE INDEX extra ON orders (external_id) WHERE external_id <> '';"},
		{"expression index", orders, index + lines + "CREATE INDEX extra ON orders (lower(external_id));"},
		{"index DESC", orders, strings.Replace(index, "(external_id)", "(external_id DESC)", 1) + lines},
		{"index unique", orders, strings.Replace(index, "CREATE INDEX", "CREATE UNIQUE INDEX", 1) + lines},
		{"INT for INTEGER", orders, index + strings.Replace(lines, "line_number INTEGER", "line_number INT", 1)},
		{"writes the history", orders, index + lines + "INSERT INTO tei_migration_history (version) SELECT 'x' WHERE 0;"},
		{"required column", o("external_id TEXT", "external_id TEXT, must TEXT NOT NULL"), index + lines},
		{"required generated column", o("external_id TEXT", "external_id TEXT, must TEXT NOT NULL AS ('x') STORED"), index + lines},
		{"NOT NULL DEFAULT NULL", o("external_id TEXT", "external_id TEXT, must TEXT NOT NULL DEFAULT NULL"), index + lines},
		{"ANALYZE", orders, index + lines + "INSERT INTO orders VALUES (1, 'a'); ANALYZE;"},
		{"a table named sqliteX", orders, index + lines + "CREATE TABLE sqliteX (a);"},
		{"AUTOINCREMENT in an unmapped table", orders, index + lines + "CREATE TABLE seq (a INTEGER PRIMARY KEY AUTOINCREMENT);"},
		{"DEFAULT (NULL)", o("external_id TEXT", "external_id TEXT, must TEXT NOT NULL DEFAULT (NULL)"), index + lines},
		{"DEFAULT 'NULL'", o("external_id TEXT", "external_id TEXT, must TEXT NOT NULL DEFAULT 'NULL'"), index + lines},
		{"a small temporary table", orders, "CREATE TEMP TABLE w AS SELECT 1 AS a; DROP TABLE w;" + index + lines},
		{"verify would fail", orders, index + lines + "INSERT INTO orders VALUES (1, 'a');"},
	} {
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
		says := "MATCH, nothing said"
		if err != nil {
			says = "REFUSED " + err.Error()
			if _, after, ok := strings.Cut(says, "still missing:"); ok {
				says = "REFUSED" + after
			}
		} else if ctx.ModelNotCompared != "" {
			says = "NOT COMPARED " + ctx.ModelNotCompared
		} else if len(ctx.ModelUnstated) != 0 {
			says = "TOLD " + strings.Join(ctx.ModelUnstated, " ; ")
		}
		t.Logf("says %-22s | %s", tc.name, strings.ReplaceAll(says, "\n", " ; "))
		if tc.name == "unchanged" && says != "MATCH, nothing said" {
			t.Fatal(says)
		}
	}
}
