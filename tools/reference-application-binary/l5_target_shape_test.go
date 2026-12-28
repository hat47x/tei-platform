package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

const (
	l5ShapeOrders = "CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY, external_id TEXT);"
	l5ShapeIndex  = "CREATE INDEX orders_external_idx ON orders (external_id);"
	l5ShapeLines  = "CREATE TABLE order_lines (order_line_id INTEGER NOT NULL PRIMARY KEY, line_number INTEGER NOT NULL UNIQUE REFERENCES orders (order_id));"
	l5ShapeNote   = "CREATE TABLE note (body TEXT);"
	l5ShapeAll    = l5ShapeOrders + l5ShapeIndex + l5ShapeLines + l5ShapeNote
)

// l5ShapeWorkspace is a Workspace whose model states two tables and whose one
// version makes them and a table of its own.
func l5ShapeWorkspace(t *testing.T, version string) string {
	t.Helper()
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
    unique order_lines_number_key {
        attribute sales.order_line.line_number
    }
    foreign-key order_lines_order_fk {
        source sales.order_line.line_number
        references sales_core.order
        target sales.order.order_id
    }
}
`
	ws := l5SQLiteWorkspace(t)
	dir := filepath.Join(ws, "databases", "sales-core", "persistence")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]string{"order.tei": order, "order-line.tei": line} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	l5WriteMigration(t, filepath.Join(ws, "databases", "sales-core", "migrations"), l5MigrationID, version)
	return ws
}

func l5Exec(t *testing.T, path, statements string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(context.Background(), statements); err != nil {
		t.Fatalf("%s: %v", statements, err)
	}
}

// l5Dump is everything a database holds: its statements and its history.
func l5Dump(t *testing.T, path string) string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	read := func(query string) [][]any {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var out [][]any
		for rows.Next() {
			values, into := make([]any, len(columns)), make([]any, len(columns))
			for i := range values {
				into[i] = &values[i]
			}
			if err := rows.Scan(into...); err != nil {
				t.Fatal(err)
			}
			out = append(out, values)
		}
		if rows.Err() != nil {
			t.Fatal(rows.Err())
		}
		return out
	}
	var out []string
	for _, object := range read("SELECT type, name, coalesce(sql, '') FROM sqlite_master") {
		out = append(out, fmt.Sprint(object...))
		if object[0] == "table" {
			for _, row := range read(fmt.Sprintf(`SELECT * FROM "%s"`, object[1])) {
				out = append(out, fmt.Sprintf("%s row %#v", object[1], row))
			}
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// The generated migrate compares the database it leaves with the model. The
// databases below are changed by hand after a first migrate: a difference in what
// the model states fails, any other is told, and neither changes the database.
func TestL5MigrateComparesTheDatabaseWithTheModel(t *testing.T) {
	binary := l5Build(t, l5ShapeWorkspace(t, l5ShapeAll))
	applied := filepath.Join(t.TempDir(), "applied.db")
	out, err := l5Run(t, binary, applied, "migrate")
	if err != nil || strings.Contains(out, "warning:") {
		t.Fatalf("first migrate: %v\n%s", err, out)
	}
	bytes, err := os.ReadFile(applied)
	if err != nil {
		t.Fatal(err)
	}
	r := func(from, to string) string {
		if strings.Count(l5ShapeAll, from) != 1 {
			t.Fatalf("%q", from)
		}
		return strings.Replace(l5ShapeAll, from, to, 1)
	}
	const all = l5ShapeAll
	const same, told, fails = "same", "told", "fails"
	for _, tc := range []struct{ name, tables, want string }{
		{"unchanged", all, same},
		{"table renamed there and back", all + "ALTER TABLE orders RENAME TO x; ALTER TABLE x RENAME TO orders;", same},
		{"other spelling", r("CREATE TABLE orders (order_id INTEGER", "create table \"Orders\" ([order_id] integer"), same},
		{"rows and ANALYZE", all + "INSERT INTO orders VALUES (1, 'a'); ANALYZE;", same},
		{"column dropped", r(l5ShapeOrders+l5ShapeIndex, "CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY);"), fails},
		{"table dropped", r(l5ShapeLines, ""), fails},
		{"type changed", r("external_id TEXT", "external_id INTEGER"), fails},
		{"NOT NULL removed", r("line_number INTEGER NOT NULL", "line_number INTEGER"), fails},
		{"primary key moved", r(l5ShapeOrders, "CREATE TABLE orders (order_id INTEGER NOT NULL UNIQUE, external_id TEXT NOT NULL PRIMARY KEY);"), fails},
		{"index dropped", r(l5ShapeIndex, ""), fails},
		{"index descending", r("(external_id);", "(external_id DESC);"), fails},
		{"index unique", r("CREATE INDEX", "CREATE UNIQUE INDEX"), fails},
		{"index collation", r("(external_id);", "(external_id COLLATE NOCASE);"), fails},
		{"foreign key removed", r(" REFERENCES orders (order_id)", ""), fails},
		{"foreign key without columns", r("REFERENCES orders (order_id)", "REFERENCES orders"), same},
		{"ON DELETE CASCADE", r("(order_id));", "(order_id) ON DELETE CASCADE);"), fails},
		{"UNIQUE removed", r(" UNIQUE", ""), fails},
		{"index added", all + "CREATE INDEX extra ON order_lines (order_line_id, line_number);", fails},
		{"partial index added", all + "CREATE INDEX extra ON orders (external_id) WHERE external_id <> '';", fails},
		{"expression index added", all + "CREATE INDEX extra ON orders (lower(external_id));", fails},
		{"default added", r("external_id TEXT", "external_id TEXT DEFAULT 'a'"), told},
		{"ON UPDATE CASCADE", r("(order_id));", "(order_id) ON UPDATE CASCADE);"), told},
		{"generated", r("external_id TEXT", "external_id TEXT AS ('x') STORED"), told},
		{"column added", all + "ALTER TABLE orders ADD COLUMN extra TEXT;", told},
		{"column added with an index", all + "ALTER TABLE orders ADD COLUMN extra TEXT; CREATE INDEX extra_idx ON orders (extra, external_id);", told},
		{"required column added", r("external_id TEXT);", "external_id TEXT, must TEXT NOT NULL);"), told},
		{"table added", all + "CREATE TABLE other (a);", told},
		{"foreign key to an added table", all + "CREATE TABLE other (a INTEGER PRIMARY KEY); ALTER TABLE orders ADD COLUMN o INTEGER REFERENCES other (a);", told},
		{"unmapped table dropped", r(l5ShapeNote, ""), told},
		{"unmapped table changed", r("body TEXT", "body INTEGER"), told},
		{"foreign key declared twice", r("REFERENCES orders (order_id)", "REFERENCES orders (order_id) REFERENCES orders (order_id)"), same},
		{"foreign key declared again with another on-update", r("REFERENCES orders (order_id)", "REFERENCES orders (order_id) REFERENCES orders (order_id) ON UPDATE CASCADE"), told},
		{"view added", all + "CREATE VIEW v AS SELECT * FROM orders;", same},
		{"column collation", r("line_number INTEGER NOT NULL", "line_number INTEGER NOT NULL COLLATE NOCASE"), fails},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			if err := os.WriteFile(path, bytes, 0o644); err != nil {
				t.Fatal(err)
			}
			l5Exec(t, path, "DROP TABLE order_lines; DROP TABLE orders; DROP TABLE note;"+tc.tables)
			before := l5Dump(t, path)
			out, err := l5Run(t, binary, path, "migrate")
			got := same
			switch {
			case err != nil:
				got = fails
			case strings.Contains(out, "warning:"):
				got = told
			}
			if got != tc.want {
				t.Fatalf("%s, want %s: %v\n%s", got, tc.want, err, out)
			}
			if got == fails && (!strings.Contains(out, "versions stay applied") || strings.Contains(out, "up to date")) {
				t.Fatalf("what a failure says:\n%s", out)
			}
			if after := l5Dump(t, path); after != before {
				t.Fatalf("migrate changed the database:\n%s\nbefore:\n%s", after, before)
			}
		})
	}

	// A difference a person corrects is gone on the next run.
	path := filepath.Join(t.TempDir(), "app.db")
	if err := os.WriteFile(path, bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	l5Exec(t, path, "DROP INDEX orders_external_idx")
	if out, err := l5Run(t, binary, path, "migrate"); err == nil || !strings.Contains(out, "missing in table orders: index orders_external_idx") {
		t.Fatalf("want the missing index: %v\n%s", err, out)
	}
	l5Exec(t, path, l5ShapeIndex)
	if out, err := l5Run(t, binary, path, "migrate"); err != nil || strings.Contains(out, "warning:") || !strings.Contains(out, "up to date") {
		t.Fatalf("after the correction: %v\n%s", err, out)
	}
}

// A run that applies a version keeps it and the rows there were, whether the
// comparison then fails, warns, or cannot be made. A history another program
// changes between the versions and the comparison leaves the database not
// compared, not different.
func TestL5MigrateKeepsWhatItAppliedWhenTheComparisonDoesNotPass(t *testing.T) {
	const second = "20261211_002"
	old := l5ShapeWorkspace(t, l5ShapeAll)
	newer := l5ShapeWorkspace(t, l5ShapeAll)
	l5WriteMigration(t, filepath.Join(newer, "databases", "sales-core", "migrations"), second, "CREATE TABLE later (a);")
	oldBinary, newerBinary := l5Build(t, old), l5Build(t, newer)

	for _, tc := range []struct {
		name, trigger, want string
		fails               bool
	}{
		{"a difference", "DROP INDEX orders_external_idx;", "missing in table orders: index orders_external_idx", true},
		{"a warning", "CREATE TABLE other (a);", "warning: not in the versions in table other", false},
		{"an unknown version", "CREATE TRIGGER arrives AFTER INSERT ON tei_migration_history WHEN new.version = '" + second + "' BEGIN INSERT INTO tei_migration_history (version, checksum, applied_at, tool) VALUES ('99999999_999', 'x', 'x', 'x'); END; DROP INDEX orders_external_idx;",
			"does not match this binary: 99999999_999 is not carried", false},
		{"another definition", "CREATE TRIGGER rewrites AFTER INSERT ON tei_migration_history WHEN new.version = '" + second + "' BEGIN UPDATE tei_migration_history SET checksum = 'x' WHERE version <> new.version; END; DROP INDEX orders_external_idx;",
			"does not match this binary: 20261211_001 has another definition", false},
		{"a row gone", "CREATE TRIGGER removes AFTER INSERT ON tei_migration_history WHEN new.version = '" + second + "' BEGIN DELETE FROM tei_migration_history WHERE version <> new.version; END; DROP INDEX orders_external_idx;",
			"does not match this binary: 20261211_001 is missing", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			if out, err := l5Run(t, oldBinary, path, "migrate"); err != nil {
				t.Fatal(err, out)
			}
			l5Exec(t, path, "INSERT INTO orders (order_id, external_id) VALUES (1, 'synthetic')")
			l5Exec(t, path, tc.trigger)
			before := strings.Split(l5Dump(t, path), "\n")
			out, err := l5Run(t, newerBinary, path, "migrate")
			if (err != nil) != tc.fails || !strings.Contains(out, "applied "+second) || !strings.Contains(out, tc.want) {
				t.Fatalf("%v\n%s", err, out)
			}
			after := l5Dump(t, path)
			if !strings.Contains(after, second) {
				t.Fatalf("the history lost %s:\n%s", second, after)
			}
			for _, line := range before {
				// The last two cases change the history themselves.
				rewritten := (tc.name == "another definition" || tc.name == "a row gone") && strings.HasPrefix(line, "tei_migration_history row")
				if !rewritten && !strings.Contains(after, line) {
					t.Fatalf("lost %s:\n%s", line, after)
				}
			}
		})
	}
}

// Where the generator could not compare, the application says so each time.
func TestL5MigrateSaysWhenNothingWasCompared(t *testing.T) {
	ws := l5ShapeWorkspace(t, l5ShapeAll+"CREATE INDEX partly ON note (body) WHERE body <> '';")
	model, err := appgen.ExtractModel(ws, l5ApplicationID)
	if err != nil {
		t.Fatal(err)
	}
	if model.ModelNotCompared == "" || model.ModelShape != nil {
		t.Fatalf("want not compared, got %q and %v", model.ModelNotCompared, model.ModelShape)
	}
	binary, path := l5Build(t, ws), filepath.Join(t.TempDir(), "app.db")
	for range 2 {
		out, err := l5Run(t, binary, path, "migrate")
		if err != nil || !strings.Contains(out, "warning: the database was not compared with the model: ") {
			t.Fatalf("%v\n%s", err, out)
		}
	}
}
