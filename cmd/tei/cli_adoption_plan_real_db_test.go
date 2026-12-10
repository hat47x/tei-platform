package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
	"tei/internal/workspace"
)

// writeSQLiteAdoptionWorkspace declares sales_core with the two tables the
// existing SQLite database has and TEI has adopted. The table names carry
// SQLite's schema qualifier (`main.`) because that is what introspection
// observed; writing `public.` here would be a different physical table.
//
// order_lines is mapped with a `note` column the real table does not have on
// purpose: the migration that would add it has not run, so the catalog and the
// declaration disagree in the drift direction (#6964 C2).
func writeSQLiteAdoptionWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: adoption_plan_sqlite\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/order.tei", `namespace sales

type CustomerId from std.identifier

data Customers {
    candidate-key CustomerKey {
        field sales.customers.customer_id
    }
    attribute customerId type std.integer
    attribute customerName type std.text
}

data OrderLines {
    candidate-key OrderLineKey {
        field sales.order_lines.order_id
        field sales.order_lines.line_no
    }
    attribute orderId type std.integer
    attribute lineNo type std.integer
    attribute note type std.text
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei", `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/customers.tei", `persist sales_core.customers {
    database sales_core
    semantic sales.customers
    table main.customers

    column sales.customers.customer_id -> customer_id storage int64 required
    column sales.customers.customer_name -> customer_name storage varchar required

    primary-key sales.customers.customer_id
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/order-lines.tei", `persist sales_core.order_lines {
    database sales_core
    semantic sales.order_lines
    table main.order_lines

    column sales.order_lines.order_id -> order_id storage int64 required
    column sales.order_lines.line_no -> line_no storage int64 required
    column sales.order_lines.note -> note storage varchar required

    primary-key sales.order_lines.order_id
    primary-key sales.order_lines.line_no
}
`)
	return root
}

// TestAdoptionPlanReadsARealDatabaseCatalog is the end-to-end path the design
// doc names as step 1: an existing database is read by the same introspection
// `tei db-introspect` uses, its snapshot is handed to `tei adoption-plan`, and
// the plan answers per observed table.
//
// The database is a real SQLite file created by this test. That makes the
// observation a real catalog read, not a hand-built snapshot: the column names,
// primary keys and the extra column that arrives after the mapping was written
// all come from SQLite's own catalog. What it still does not establish is an
// Owner decision, a write, or a migration: the plan is read-only and says so.
func TestAdoptionPlanReadsARealDatabaseCatalog(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// The legacy system's own schema. The declaration names a `note` column the
	// table does not have (the migration that would add it has not run), so the
	// catalog and the declaration disagree: that is the drift direction under
	// #6964 C2. A column the catalog has and the declaration does not name would
	// be a fact about the table, not drift.
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE order_lines (
			order_id INTEGER NOT NULL,
			line_no INTEGER NOT NULL,
			PRIMARY KEY (order_id, line_no)
		);
		CREATE TABLE shipping_notes (
			note_id INTEGER PRIMARY KEY,
			body TEXT
		);
	`); err != nil {
		t.Fatal(err)
	}

	// Read the real catalog through the provider `tei db-introspect` uses.
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("legacy.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(),
		sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
	if err != nil {
		t.Fatalf("introspect: %v", err)
	}

	// The Workspace adopts customers and order_lines, and nothing else.
	root := writeSQLiteAdoptionWorkspace(t)
	observedPath := filepath.Join(t.TempDir(), "observed.json")
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(observedPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	// The workspace fixture declares sales_core; the snapshot's Database is the
	// instance's Definition, so point the plan at the same ID the Workspace has.
	observed := snapshot
	observed.Database = "sales_core"

	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	plan := adoption.Build(loaded.World, observed)

	rows := map[string]adoption.TableAdoption{}
	for _, row := range plan.Tables {
		rows[row.Table] = row
	}
	if len(plan.Tables) != 3 {
		t.Fatalf("observed %d tables, want 3 (%v)", len(plan.Tables), tableNames(plan))
	}

	// customers is fully adopted: the mapping covers both observed columns.
	customers, ok := rows["main.customers"]
	if !ok {
		t.Fatalf("main.customers missing; tables=%v", tableNames(plan))
	}
	if customers.State != adoption.CoverageModelled {
		t.Fatalf("main.customers state=%q, want modelled (reasons=%v)", customers.State, customers.Reasons)
	}
	if customers.NextStep != adoption.StepNone {
		t.Fatalf("main.customers nextStep=%q, want none", customers.NextStep)
	}

	// order_lines drifted: the declaration names a `note` column the real catalog
	// does not have. The plan must say so rather than call the table modelled.
	orderLines, ok := rows["main.order_lines"]
	if !ok {
		t.Fatalf("main.order_lines missing; tables=%v", tableNames(plan))
	}
	if orderLines.State != adoption.CoverageMappedWithDrift {
		t.Fatalf("main.order_lines state=%q, want mapped-with-drift (reasons=%v)", orderLines.State, orderLines.Reasons)
	}
	if orderLines.NextStep != adoption.StepReconcileMapping {
		t.Fatalf("main.order_lines nextStep=%q, want reconcile-mapping", orderLines.NextStep)
	}
	if len(orderLines.MissingInCatalog) != 1 || orderLines.MissingInCatalog[0] != "note" {
		t.Fatalf("main.order_lines missingInCatalog=%v, want [note]", orderLines.MissingInCatalog)
	}

	// shipping_notes is untouched by TEI. The existing system keeps working and
	// the plan only names it as a candidate.
	notes, ok := rows["main.shipping_notes"]
	if !ok {
		t.Fatalf("main.shipping_notes missing; tables=%v", tableNames(plan))
	}
	if notes.State != adoption.CoverageCandidateOnly {
		t.Fatalf("main.shipping_notes state=%q, want candidate-only (reasons=%v)", notes.State, notes.Reasons)
	}
	if notes.NextStep != adoption.StepModelTable {
		t.Fatalf("main.shipping_notes nextStep=%q, want model-table", notes.NextStep)
	}

	// The plan's own limits must survive the real read.
	if len(plan.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits empty after a real catalog read")
	}
}

func tableNames(plan adoption.Plan) []string {
	out := make([]string, 0, len(plan.Tables))
	for _, row := range plan.Tables {
		out = append(out, row.Table)
	}
	return out
}

// TestAdoptionPlanObservedSnapshotIsTheIntrospectionOutput keeps the two
// commands wired the way the design doc claims: the bytes `db-introspect` writes
// are the bytes `adoption-plan -observed` reads. A separate snapshot type in
// between would let the two drift.
func TestAdoptionPlanObservedSnapshotIsTheIntrospectionOutput(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "wire.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE customers (customer_id INTEGER PRIMARY KEY, customer_name TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}

	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID("wire.dev"),
		Definition: core.MustCanonicalID("sales_core"),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(),
		sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
	if err != nil {
		t.Fatal(err)
	}

	// What db-introspect writes for -semantic=false.
	path := filepath.Join(t.TempDir(), "observed.json")
	encoded, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	// What adoption-plan -observed reads.
	var read physical.SchemaSnapshot
	if err := decodeJSONFile(path, &read); err != nil {
		t.Fatalf("adoption-plan cannot read the introspection output: %v", err)
	}
	if read.Database != snapshot.Database {
		t.Fatalf("database %q != %q", read.Database, snapshot.Database)
	}
	if len(read.Tables) != len(snapshot.Tables) {
		t.Fatalf("tables %d != %d", len(read.Tables), len(snapshot.Tables))
	}
}

// introspectSQLiteFile opens a real SQLite file, creates the given schema, and
// returns the catalog snapshot the way `tei db-introspect` would.
func introspectSQLiteFile(t *testing.T, dsn, definition, ddl string) physical.SchemaSnapshot {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(ddl); err != nil {
		t.Fatalf("create schema in %s: %v", definition, err)
	}
	instance := environment.DatabaseInstance{
		ID:         core.MustCanonicalID(definition + ".dev"),
		Definition: core.MustCanonicalID(definition),
		Provider:   environment.ProviderSQLite,
	}
	snapshot, err := provider.Introspect(context.Background(),
		sqlite.Provider{Catalog: sqlite.SQLCatalogReader{DB: db}}, instance)
	if err != nil {
		t.Fatalf("introspect %s: %v", definition, err)
	}
	snapshot.Database = core.MustCanonicalID(definition)
	return snapshot
}

// TestAdoptionOverviewReadsTwoRealDatabaseCatalogues is the end-to-end path for
// the overview aspect: two real SQLite files are read through the same
// introspection `tei db-introspect` uses, one declared managed in the Workspace
// and one not, and the overview must plan the managed one while reporting the
// other as unmanaged without counting its tables.
//
// This is a real catalog read of two real databases. It is still not an Owner
// decision, a write, or a migration.
func TestAdoptionOverviewReadsTwoRealDatabaseCatalogues(t *testing.T) {
	managed := introspectSQLiteFile(t, filepath.Join(t.TempDir(), "managed.db"), "sales_core", `
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE order_lines (
			order_id INTEGER NOT NULL,
			line_no INTEGER NOT NULL,
			PRIMARY KEY (order_id, line_no)
		);
	`)
	outside := introspectSQLiteFile(t, filepath.Join(t.TempDir(), "outside.db"), "reporting_core", `
		CREATE TABLE daily_totals (
			day TEXT PRIMARY KEY,
			total NUMERIC
		);
	`)

	root := writeSQLiteAdoptionWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}

	overview := adoption.BuildOverview(loaded.World, []physical.SchemaSnapshot{managed, outside})

	// Only the managed database is planned.
	if len(overview.Databases) != 1 {
		t.Fatalf("planned databases=%d, want 1 (sales_core)", len(overview.Databases))
	}
	sales := overview.Databases[0]
	if sales.Database != "sales_core" {
		t.Fatalf("database=%q", sales.Database)
	}
	// Two real tables were observed, one mapped (customers) and one drifted
	// (order_lines declares a note column the catalog does not have).
	if sales.Tables != 2 {
		t.Fatalf("tables=%d, want 2", sales.Tables)
	}
	if sales.Adopted != 1 {
		t.Fatalf("adopted=%d, want 1 (customers, from the real catalog)", sales.Adopted)
	}
	if sales.NotAdopted != 1 {
		t.Fatalf("notAdopted=%d, want 1 (order_lines drifted)", sales.NotAdopted)
	}

	// The undeclared database is reported with its real table count and kept out
	// of the totals.
	if len(overview.Unmanaged) != 1 {
		t.Fatalf("unmanaged=%+v, want 1", overview.Unmanaged)
	}
	if overview.Unmanaged[0].Database != "reporting_core" {
		t.Fatalf("unmanaged database=%q", overview.Unmanaged[0].Database)
	}
	if overview.Unmanaged[0].Tables != 1 {
		t.Fatalf("unmanaged tables=%d, want 1", overview.Unmanaged[0].Tables)
	}
	if overview.Totals.Tables != 2 {
		t.Fatalf("totals.tables=%d, want 2 (only the managed database)", overview.Totals.Tables)
	}
}
