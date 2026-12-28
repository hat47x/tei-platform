package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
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
		unstated            string // everything the generation tells, one item a line
	}{
		{name: "the versions make the model", first: orders, second: index + lines},
		{name: "a later version corrects an earlier one", first: `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY);`, second: `ALTER TABLE orders ADD COLUMN external_id TEXT;` + index + lines},
		{name: "a table the model does not name", first: orders + index + lines, second: `CREATE TABLE note (body TEXT);`, unstated: "main.note"},
		{name: "a required column the model does not name", first: strings.Replace(orders, "external_id TEXT", "external_id TEXT, must TEXT NOT NULL", 1), second: index + lines, unstated: "main.orders.must (NOT NULL without a default: an INSERT that leaves it out fails, unless the column is generated)"},
		{name: "a required column whose default is NULL", first: strings.Replace(orders, "external_id TEXT", "external_id TEXT, must TEXT NOT NULL DEFAULT NULL", 1), second: index + lines, unstated: "main.orders.must (NOT NULL without a default: an INSERT that leaves it out fails, unless the column is generated)"},
		{name: "tables SQLite makes itself", first: strings.Replace(orders, "PRIMARY KEY", "PRIMARY KEY AUTOINCREMENT", 1), second: index + lines + `INSERT INTO orders (external_id) VALUES ('a'); ANALYZE;`},
		{name: "a required column with a default", first: strings.Replace(orders, "external_id TEXT", "external_id TEXT, must TEXT NOT NULL DEFAULT 'a'", 1), second: index + lines, unstated: "main.orders.must"},
		{name: "what the model cannot state", first: strings.Replace(orders, "external_id TEXT", "external_id TEXT DEFAULT 'a'", 1), second: index + strings.Replace(lines, "(order_id)", "(order_id) ON UPDATE CASCADE", 1), unstated: "default of main.orders.external_id\nonUpdate cascade of the foreign key on main.order_lines (line_number)"},
		{name: "another delete action", first: orders, second: index + strings.Replace(lines, "(order_id)", "(order_id) ON DELETE CASCADE", 1), want: []string{"drop-foreign-key main.order_lines (line_number) to orders (order_id), on delete cascade", "add-foreign-key main.order_lines (line_number) to orders (order_id), on delete no-action"}},
		{name: "another index", first: orders, second: `CREATE UNIQUE INDEX orders_external_idx ON orders (external_id DESC);` + lines, want: []string{"drop-index main.orders orders_external_idx unique (external_id desc)", "add-index main.orders orders_external_idx (external_id)"}},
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
				if got := strings.Join(ctx.ModelUnstated, "\n"); got != tc.unstated {
					t.Fatalf("told %q, want %q", got, tc.unstated)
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

// The command on the reference mappings, as a person runs it. Matching versions
// make an application whose migrate leaves the tables the model states; a
// difference leaves no file; a comparison that was not made says so and is not
// reported as a match.
func TestL5CommandTellsAMatchADifferenceAndNoComparison(t *testing.T) {
	if os.Getenv("GOOS") != "" || os.Getenv("GOARCH") != "" {
		t.Skip("requires native generated-binary execution")
	}
	const databaseID = "sales_core"
	reference := filepath.Join(repoRoot(t), "reference", "workspace")
	loaded, err := workspace.Load(reference)
	if err != nil {
		t.Fatal(err)
	}
	desired, err := realization.RealizeDesired(realization.WithSemanticVarcharWidths(loaded.World.Persistence, realization.SemanticAttributeIndex(loaded.World)), databaseID, environment.ProviderSQLite)
	if err != nil {
		t.Fatal(err)
	}
	missing := func(actual physical.SchemaSnapshot) []schemadiff.Change {
		t.Helper()
		diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderSQLite)
		if err != nil {
			t.Fatal(err)
		}
		return diff.Changes
	}
	statements, err := migration.Render(environment.ProviderSQLite, schemadiff.Diff{Changes: missing(physical.SchemaSnapshot{Database: databaseID})})
	if err != nil {
		t.Fatal(err)
	}
	model := strings.Join(statements, "\n")
	command := filepath.Join(t.TempDir(), "generate.exe")
	if out, err := exec.Command("go", "build", "-o", command, "./cmd/tei-application-binary").CombinedOutput(); err != nil {
		t.Fatalf("build the command: %v, %s", err, out)
	}

	for _, tc := range []struct{ name, sql, stderr string }{
		{"match", model, ""},
		{"difference", `CREATE TABLE orders (order_id INTEGER NOT NULL PRIMARY KEY);`, "add-column main.orders.customer_id: INTEGER NOT NULL"},
		{"no comparison", model + "\nSELECT no_such_function();", "warning: whether the versions make the tables the model states was not checked: migration " + l5MigrationID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, out := filepath.Join(t.TempDir(), "ws"), filepath.Join(t.TempDir(), "out")
			if err := copyTree(reference, ws); err != nil {
				t.Fatal(err)
			}
			versions := filepath.Join(ws, "databases", "sales-core", "migrations")
			if err := os.RemoveAll(versions); err != nil {
				t.Fatal(err)
			}
			l5WriteMigration(t, versions, l5MigrationID, tc.sql)
			binary := filepath.Join(t.TempDir(), "app.exe")
			cmd := exec.Command(command, "-workspace", ws, "-application", l5ApplicationID, "-out", out, "-binary", binary)
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			t.Logf("%v, stderr: %s", err, stderr.String())
			if !strings.Contains(stderr.String(), tc.stderr) || tc.stderr == "" && strings.Contains(stderr.String(), "warning:") {
				t.Fatalf("stderr does not say %q", tc.stderr)
			}
			_, noFiles := os.Stat(out)
			_, noBinary := os.Stat(binary)
			if tc.name == "difference" {
				if err == nil || !os.IsNotExist(noFiles) || !os.IsNotExist(noBinary) {
					t.Fatalf("want a failure that writes nothing: %v, %v, %v", err, noFiles, noBinary)
				}
				return
			}
			if err != nil || noFiles != nil || noBinary != nil {
				t.Fatalf("want an application: %v, %v, %v", err, noFiles, noBinary)
			}
			if recorded := strings.Contains(stdout.String(), `"modelNotCompared"`); recorded != (tc.name == "no comparison") {
				t.Fatalf("the receipt does not tell a match from no comparison: %s", stdout.String())
			}
			if tc.name != "match" {
				return
			}
			dsn := filepath.Join(t.TempDir(), "app.db")
			if out, err := l5Run(t, binary, dsn, "migrate"); err != nil {
				t.Fatalf("migrate: %v, %s", err, out)
			}
			db, err := sql.Open("sqlite", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			observed, err := sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}.Introspect(context.Background(), environment.DatabaseInstance{Definition: databaseID, Provider: environment.ProviderSQLite})
			if err != nil {
				t.Fatal(err)
			}
			if changes := missing(observed); len(observed.Tables) != 3 || len(changes) != 0 {
				t.Fatalf("after migrate: %d tables, want 2 and the history; still missing %+v", len(observed.Tables), changes)
			}
		})
	}
}
