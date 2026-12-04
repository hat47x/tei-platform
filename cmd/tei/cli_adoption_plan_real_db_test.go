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
// order_lines is mapped without discount_pct on purpose: the existing system
// added that column later, so the real catalog and the declaration disagree.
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

	// The legacy system's own schema. order_lines.discount_pct was added by the
	// existing system after TEI mapped the table, so the catalog will show drift
	// the mapping cannot know about.
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE order_lines (
			order_id INTEGER NOT NULL,
			line_no INTEGER NOT NULL,
			discount_pct NUMERIC,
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

	// order_lines drifted: the real catalog has discount_pct, the mapping does
	// not. The plan must say so rather than call the table modelled.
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
	if len(orderLines.UnmappedInMapping) != 1 || orderLines.UnmappedInMapping[0] != "discount_pct" {
		t.Fatalf("main.order_lines unmappedInMapping=%v, want [discount_pct]", orderLines.UnmappedInMapping)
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
