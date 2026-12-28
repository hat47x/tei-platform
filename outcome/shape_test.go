package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/realization"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
	"tei/internal/workspace"
	"tei/tools/reference-application-binary/internal/appgen"
)

// One row for each column, index, unique constraint and foreign key: its table,
// what the model can state, what it cannot, and the columns it reads.
const reviewShape = `
WITH t AS (SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite@_%' ESCAPE '@' AND lower(name) <> 'tei_migration_history')
SELECT lower(t.name), 'column ' || lower(c.name) || ' ' || lower(c.type) || ' notnull=' || c."notnull" || ' pk=' || c.pk,
       'default=' || coalesce(c.dflt_value, '-') || ' hidden=' || c.hidden, lower(c.name)
  FROM t, pragma_table_xinfo(t.name) c
UNION ALL
SELECT lower(t.name), CASE i.origin WHEN 'u' THEN 'unique' ELSE 'index ' || lower(i.name) || ' unique=' || i."unique" || ' partial=' || i.partial END
       || (SELECT group_concat(coalesce(' ' || lower(x.name), ' <expression>') || ' desc=' || x."desc" || ' ' || x.coll, ',') FROM (SELECT * FROM pragma_index_xinfo(i.name) WHERE key = 1 ORDER BY seqno) x),
       '', (SELECT group_concat(lower(x.name)) FROM pragma_index_xinfo(i.name) x WHERE x.key = 1)
  FROM t, pragma_index_list(t.name) i WHERE i.origin <> 'pk'
UNION ALL
SELECT lower(t.name), 'foreign-key ' || group_concat(lower(f."from") || '>' || lower(coalesce(f."to", '')), ',') || ' ' || lower(f."table") || ' on-delete=' || f.on_delete,
       'on-update=' || f.on_update, group_concat(lower(f."from"))
  FROM t, pragma_foreign_key_list(t.name) f GROUP BY t.name, f.id`

type reviewRow struct{ table, stated, unstated, columns string }

func reviewRead(t *testing.T, db *sql.DB) (out []reviewRow) {
	t.Helper()
	rows, err := db.Query(reviewShape)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r reviewRow
		var columns sql.NullString
		if err := rows.Scan(&r.table, &r.stated, &r.unstated, &columns); err != nil {
			t.Fatal(err)
		}
		r.columns = columns.String
		out = append(out, r)
	}
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	return out
}

// Compares two readings: what the model states fails, the rest is told.
func reviewJudge(want, got []reviewRow, mapped map[string]bool) (fails, tells []string) {
	unmapped := func(r reviewRow) bool {
		return !mapped[r.table] || r.columns != "" && slices.ContainsFunc(strings.Split(r.columns, ","), func(c string) bool { return !mapped[r.table+"."+c] })
	}
	missing := func(from, in []reviewRow, word string) {
		for _, r := range from {
			i := slices.IndexFunc(in, func(o reviewRow) bool { return o.table == r.table && o.stated == r.stated })
			switch line := word + " " + r.table + " " + r.stated; {
			case i < 0 && unmapped(r):
				tells = append(tells, line)
			case i < 0:
				fails = append(fails, line)
			case word == "missing" && in[i].unstated != r.unstated:
				tells = append(tells, r.table+" "+r.stated+": "+r.unstated+" became "+in[i].unstated)
			}
		}
	}
	missing(want, got, "missing")
	missing(got, want, "extra")
	return fails, tells
}

func TestReviewShapeAgainstTheModel(t *testing.T) {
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
	const (
		orders = "CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY, external_id TEXT);"
		index  = "CREATE INDEX orders_external_idx ON orders (external_id);"
		lines  = "CREATE TABLE order_lines (order_line_id INTEGER NOT NULL PRIMARY KEY, line_number INTEGER NOT NULL UNIQUE REFERENCES orders (order_id));"
		note   = "CREATE TABLE note (body TEXT);"
		all    = orders + index + lines + note
	)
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
	loaded, err := workspace.Load(ws)
	if err != nil {
		t.Fatal(err)
	}
	desired, err := realization.RealizeDesired(loaded.World.Persistence, "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	mapped := map[string]bool{}
	for _, table := range desired.Tables {
		mapped[strings.ToLower(table.Name)] = true
		for _, column := range table.Columns {
			mapped[strings.ToLower(table.Name+"."+column.Name)] = true
		}
	}
	open := func(statements string) *sql.DB {
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { db.Close() })
		if _, err := db.Exec(statements); err != nil {
			t.Fatalf("%s: %v", statements, err)
		}
		return db
	}
	r := func(from, to string) string {
		if strings.Count(all, from) != 1 {
			t.Fatalf("%q", from)
		}
		return strings.Replace(all, from, to, 1)
	}
	var version string
	if err := open("").QueryRow("SELECT sqlite_version()").Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("says SQLite %s", version)
	want := reviewRead(t, open(all))
	differ := 0
	cases := [][2]string{
		{"unchanged", all},
		{"table renamed there and back", all + "ALTER TABLE orders RENAME TO x; ALTER TABLE x RENAME TO orders;"},
		{"other spelling", r("CREATE TABLE orders (order_id INTEGER", "create table \"Orders\" ([order_id] integer")},
		{"rows and ANALYZE", all + "INSERT INTO orders VALUES (1, 'a'); ANALYZE;"},
		{"column dropped", r("external_id TEXT);"+"CREATE INDEX orders_external_idx ON orders (external_id);", "x TEXT);")},
		{"table dropped", r(lines, "")},
		{"type changed", r("external_id TEXT", "external_id INTEGER")},
		{"NOT NULL removed", r("line_number INTEGER NOT NULL", "line_number INTEGER")},
		{"primary key moved", r(orders, "CREATE TABLE orders (order_id INTEGER NOT NULL UNIQUE, external_id TEXT NOT NULL PRIMARY KEY);")},
		{"index dropped", r(index, "")},
		{"index descending", r("(external_id);", "(external_id DESC);")},
		{"index unique", r("CREATE INDEX", "CREATE UNIQUE INDEX")},
		{"index collation", r("(external_id);", "(external_id COLLATE NOCASE);")},
		{"foreign key removed", r(" REFERENCES orders (order_id)", "")},
		{"foreign key without columns", r("REFERENCES orders (order_id)", "REFERENCES orders")},
		{"ON DELETE CASCADE", r("(order_id));", "(order_id) ON DELETE CASCADE);")},
		{"UNIQUE removed", r(" UNIQUE", "")},
		{"index added", all + "CREATE INDEX extra ON order_lines (order_line_id, line_number);"},
		{"partial index added", all + "CREATE INDEX extra ON orders (external_id) WHERE external_id <> '';"},
		{"expression index added", all + "CREATE INDEX extra ON orders (lower(external_id));"},
		{"default added", r("external_id TEXT", "external_id TEXT DEFAULT 'a'")},
		{"ON UPDATE CASCADE", r("(order_id));", "(order_id) ON UPDATE CASCADE);")},
		{"generated", r("external_id TEXT", "external_id TEXT AS ('x') STORED")},
		{"column added", all + "ALTER TABLE orders ADD COLUMN extra TEXT;"},
		{"column added with an index", all + "ALTER TABLE orders ADD COLUMN extra TEXT; CREATE INDEX extra_idx ON orders (extra, external_id);"},
		{"required column added", r("external_id TEXT);", "external_id TEXT, must TEXT NOT NULL);")},
		{"table added", all + "CREATE TABLE other (a);"},
		{"foreign key to an added table", all + "CREATE TABLE other (a INTEGER PRIMARY KEY); ALTER TABLE orders ADD COLUMN o INTEGER REFERENCES other (a);"},
		{"unmapped table dropped", r(note, "")},
		{"unmapped table changed", r("body TEXT", "body INTEGER")},
		{"view added", all + "CREATE VIEW v AS SELECT * FROM orders;"},
		{"column collation", r("line_number INTEGER NOT NULL", "line_number INTEGER NOT NULL COLLATE NOCASE")},
	}
	for _, tc := range cases {
		db := open(tc[1])
		existing := ""
		actual, err := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}.Introspect(context.Background(), environment.DatabaseInstance{Definition: "sales_core", Provider: environment.ProviderSQLite})
		if err != nil {
			existing = "UNREADABLE"
		} else {
			diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderSQLite)
			if err == nil {
				err = schemadiff.RequireResolved(diff)
			}
			var kept []string
			undeclared := len(diff.Undeclared)
			if err == nil {
				diff, kept, err = migration.KeepUnmapped(diff, actual)
			}
			switch {
			case err != nil:
				existing = "UNRESOLVED"
			case len(diff.Changes) != 0:
				existing = "fails"
			case len(kept)+undeclared != 0:
				existing = "tells"
			default:
				existing = "same"
			}
		}
		fails, tells := reviewJudge(want, reviewRead(t, db), mapped)
		shape := "same"
		if len(fails) != 0 {
			shape = "fails"
		} else if len(tells) != 0 {
			shape = "tells"
		}
		mark := ""
		if (existing == "fails") != (shape == "fails") {
			mark = "  <<<"
			differ++
		}
		t.Logf("says %-30s existing %-10s shape %-5s%s %s", tc[0], existing, shape, mark, strings.Join(append(fails, tells...), " ; "))
	}
	t.Logf("says %d of %d differ in fails", differ, len(cases))
}

// Whether the generated application can write to the tables it was compared on.
func TestReviewTheCommandOnTheTablesOfTheModel(t *testing.T) {
	loaded, err := workspace.Load(filepath.Join(repoRoot(t), "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	desired, err := realization.RealizeDesired(realization.WithSemanticVarcharWidths(loaded.World.Persistence, realization.SemanticAttributeIndex(loaded.World)), "sales_core", environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	diff, err := migration.CompareApplicationSchema(desired, physical.SchemaSnapshot{Database: "sales_core"}, environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.Render(environment.ProviderSQLite, diff)
	if err != nil {
		t.Fatal(err)
	}
	const fixed = `CREATE TABLE orders (id TEXT PRIMARY KEY, customer_id TEXT, amount TEXT, currency TEXT, created_at TEXT);`
	for _, tc := range []struct {
		name, version string
		mapping       bool
	}{
		{"tables of the model", strings.Join(statements, "\n"), true},
		{"tables of the fixed SQL, with the model", fixed, true},
		{"tables of the fixed SQL, without the model", fixed, false},
	} {
		ws := l5SQLiteWorkspace(t)
		if tc.mapping {
			for _, name := range []string{"persistence", "relation-storage"} {
				if err := copyTree(filepath.Join(repoRoot(t), "reference", "workspace", "databases", "sales-core", name), filepath.Join(ws, "databases", "sales-core", name)); err != nil {
					t.Fatal(err)
				}
			}
		}
		l5WriteMigration(t, filepath.Join(ws, "databases", "sales-core", "migrations"), l5MigrationID, tc.version)
		if _, err := appgen.ExtractModel(ws, l5ApplicationID); err != nil {
			t.Logf("says %s: the generation is refused: %.260s", tc.name, strings.ReplaceAll(err.Error(), "\n", " ; "))
			continue
		}
		binary, dsn := l5Build(t, ws), filepath.Join(t.TempDir(), "app.db")
		if out, err := l5Run(t, binary, dsn, "migrate"); err != nil {
			t.Fatal(err, out)
		}
		for _, args := range [][]string{{"command", l5ApplicationID + ".submit_order"}, {"query", l5ApplicationID + ".recent_orders", "5"}} {
			cmd := exec.Command(binary, args...)
			cmd.Env = append(os.Environ(), "TEI_DSN="+dsn)
			cmd.Stdin = strings.NewReader(`{"id":"o1","customerId":"c1","amount":"1","currency":"JPY"}`)
			out, err := cmd.CombinedOutput()
			t.Logf("says %s: %s: %v %s", tc.name, args[1], err, strings.TrimSpace(fmt.Sprintf("%.200s", out)))
		}
	}
}
