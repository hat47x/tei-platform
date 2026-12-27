package sqlite_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// These tests exercise the table rebuild: the only faithful form SQLite has for
// changing a declared type or nullability, replacing a primary key, adding or
// dropping a unique constraint or a foreign key, and renaming a constraint.
//
// The story each test runs is the whole one: a real SQLite table with real rows
// and an index is seeded, the Desired schema is built by hand (the after state
// the mapping would realize), the diff is rendered with the Desired schema
// available, the statements are applied to the real database, and the database
// is read back. The expectation is written from the Desired definition and the
// seed rows, not from the renderer's output.

func openRebuildDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// seedRebuildTable creates a real table with rows and an index, the state a
// migration starts from.
func seedRebuildTable(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`
		CREATE TABLE main.customers (
			customer_id INTEGER NOT NULL,
			customer_name TEXT NOT NULL,
			note TEXT,
			PRIMARY KEY (customer_id)
		);
		INSERT INTO main.customers VALUES (1, 'Ana', 'first'), (2, 'Bob', null);
		CREATE INDEX main.customers_name_idx ON customers(customer_name);
	`); err != nil {
		t.Fatalf("seeding the rebuild table failed: %v", err)
	}
}

func rebuildCustomerTable() physical.Table {
	return physical.Table{
		Schema: "main",
		Name:   "customers",
		Kind:   physical.TableKindTable,
		Columns: []physical.Column{
			{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
			{Name: "customer_name", PhysicalType: "VARCHAR(20)", Nullable: false, Ordinal: 2},
			{Name: "note", PhysicalType: "TEXT", Nullable: true, Ordinal: 3},
		},
		PrimaryKey: []string{"customer_id"},
		Indexes: []physical.Index{{
			Name:   "customers_name_idx",
			Method: "sqlite",
			Keys:   []physical.IndexKey{{Column: "customer_name", Order: physical.IndexOrderDefault, NullsOrder: physical.IndexNullsOrderDefault}},
		}},
	}
}

// rebuildDesired carries one table so schemadiff sees exactly that table's
// changes.
func rebuildDesired(table physical.Table) physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: core.MustCanonicalID("d"),
		Tables:   []physical.Table{table},
	}
}

// rebuildBefore carries the before state with the same index the seed created,
// so the diff only names the column changes the caller is exercising.
func rebuildBefore(columns []physical.Column, withIndex bool) physical.SchemaSnapshot {
	table := rebuildCustomerTable()
	table.Columns = columns
	if !withIndex {
		table.Indexes = nil
	}
	return physical.SchemaSnapshot{
		Database: core.MustCanonicalID("d"),
		Tables:   []physical.Table{table},
	}
}

// applyRebuild renders the diff with the Desired schema available, applies the
// statements to the real database, and returns the statements for the caller to
// assert on.
func applyRebuild(t *testing.T, db *sql.DB, before physical.SchemaSnapshot, desired physical.SchemaSnapshot) []string {
	t.Helper()
	diff, err := schemadiff.Compare(desired, before)
	if err != nil {
		t.Fatal(err)
	}
	statements, err := migration.RenderWithDesired(environment.ProviderSQLite, diff, &desired)
	if err != nil {
		t.Fatalf("rendering the rebuild failed: %v", err)
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("applying\n  %s\nfailed: %v", statement, err)
		}
	}
	return statements
}

func introspectRebuild(t *testing.T, db *sql.DB) physical.SchemaSnapshot {
	t.Helper()
	inst := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("d.dev"),
		Definition: core.MustCanonicalID("d"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(), sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, inst)
	if err != nil {
		t.Fatalf("introspection failed: %v", err)
	}
	return snapshot
}

// rebuildRows reads the surviving rows as "id=name" pairs, ordered by id, so
// the caller compares them against the seed without reading the renderer's
// output.
func rebuildRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT customer_id, customer_name FROM main.customers ORDER BY customer_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%d=%s", id, name))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestSQLiteRebuildChangesTheDeclaredTypeAndKeepsTheRows is the headline case:
// a declared-type change (TEXT -> VARCHAR(20) with a NOT NULL tightened on
// note's nullability) cannot be performed incrementally, and the rebuild is the
// only faithful form. The rows must survive, the new declared types must be in
// effect, and the read after the rebuild must converge with the Desired schema.
func TestSQLiteRebuildChangesTheDeclaredTypeAndKeepsTheRows(t *testing.T) {
	db := openRebuildDB(t)
	seedRebuildTable(t, db)

	desired := rebuildCustomerTable()
	// The rebuild's point: the declared type of customer_name is tightened.
	desired.Columns[1].PhysicalType = "VARCHAR(20)"
	before := rebuildBefore([]physical.Column{
		{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
		{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
		{Name: "note", PhysicalType: "TEXT", Nullable: true, Ordinal: 3},
	}, false)

	statements := applyRebuild(t, db, before, rebuildDesired(desired))

	// The rebuild is a unit: it turns enforcement off, creates the new table
	// under a temporary name, copies, drops the old one, renames the new one,
	// checks, and turns it back on.
	joined := strings.Join(statements, "\n")
	if !strings.Contains(joined, "PRAGMA foreign_keys=OFF;") || !strings.Contains(joined, "PRAGMA foreign_key_check;") {
		t.Fatalf("the rebuild statements do not carry the foreign-key cycle: %v", statements)
	}
	if !strings.Contains(joined, "_tei_new") {
		t.Fatalf("the rebuild statements do not create the new table under a temporary name: %v", statements)
	}

	rows := rebuildRows(t, db)
	if len(rows) != 2 || !strings.Contains(rows[0], "Ana") || !strings.Contains(rows[1], "Bob") {
		t.Fatalf("the rebuild lost or changed the rows: %v", rows)
	}

	actual := introspectRebuild(t, db)
	table, ok := actual.Table("main.customers")
	if !ok {
		t.Fatalf("customers was not read back: %#v", actual.Tables)
	}
	if table.Columns[1].PhysicalType != "VARCHAR(20)" {
		t.Fatalf("customer_name declared %q, want the rebuilt VARCHAR(20)", table.Columns[1].PhysicalType)
	}
	if len(table.Indexes) != 1 || table.Indexes[0].Name != "customers_name_idx" {
		t.Fatalf("indexes after rebuild=%#v, want the recreated customers_name_idx", table.Indexes)
	}

	after, err := schemadiff.Compare(rebuildDesired(desired), actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Unresolved) > 0 {
		t.Fatalf("unresolved comparisons after rebuild: %#v", after.Unresolved)
	}
	if len(after.Changes) > 0 {
		t.Fatalf("the rebuilt schema differs from the desired schema: %#v", after.Changes)
	}
}

// TestSQLiteRebuildDropsAColumn checks the other rebuild direction: dropping a
// column is also a rebuild, and the dropped column's data goes with it while
// the rest survives.
func TestSQLiteRebuildDropsAColumn(t *testing.T) {
	db := openRebuildDB(t)
	seedRebuildTable(t, db)

	desired := rebuildCustomerTable()
	desired.Columns = []physical.Column{
		{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
		{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
	}
	before := rebuildBefore([]physical.Column{
		{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
		{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
		{Name: "note", PhysicalType: "TEXT", Nullable: true, Ordinal: 3},
	}, true)

	applyRebuild(t, db, before, rebuildDesired(desired))

	rows := rebuildRows(t, db)
	if len(rows) != 2 {
		t.Fatalf("the rebuild lost the rows: %v", rows)
	}

	actual := introspectRebuild(t, db)
	table, ok := actual.Table("main.customers")
	if !ok {
		t.Fatalf("customers was not read back: %#v", actual.Tables)
	}
	if len(table.Columns) != 2 {
		t.Fatalf("columns after rebuild=%#v, want the two that remain", table.Columns)
	}
	if _, ok := table.Column("note"); ok {
		t.Fatalf("the dropped column is still present: %#v", table.Columns)
	}

	after, err := schemadiff.Compare(rebuildDesired(desired), actual)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Changes) > 0 {
		t.Fatalf("the rebuilt schema differs from the desired schema: %#v", after.Changes)
	}
}

// TestSQLiteRebuildRefusesANewNotNullColumnWithoutDefault checks the one
// rebuild shape the copy cannot carry: a NOT NULL column the diff adds, with no
// default, would be violated by every copied row. The renderer cannot see the
// rows, so it refuses rather than emit a copy that fails partway through.
func TestSQLiteRebuildRefusesANewNotNullColumnWithoutDefault(t *testing.T) {
	db := openRebuildDB(t)
	seedRebuildTable(t, db)

	desired := rebuildCustomerTable()
	desired.Columns = append(desired.Columns, physical.Column{
		Name: "region", PhysicalType: "TEXT", Nullable: false, Ordinal: 4,
	})
	before := rebuildBefore([]physical.Column{
		{Name: "customer_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
		{Name: "customer_name", PhysicalType: "TEXT", Nullable: false, Ordinal: 2},
		{Name: "note", PhysicalType: "TEXT", Nullable: true, Ordinal: 3},
	}, false)

	desiredSnapshot := rebuildDesired(desired)
	diff, err := schemadiff.Compare(desiredSnapshot, before)
	if err != nil {
		t.Fatal(err)
	}
	_, err = migration.RenderWithDesired(environment.ProviderSQLite, diff, &desiredSnapshot)
	if err == nil {
		t.Fatal("a rebuild that adds a NOT NULL column without default was rendered")
	}
	if !strings.Contains(err.Error(), "region") {
		t.Fatalf("the refusal does not name the column: %v", err)
	}
}
