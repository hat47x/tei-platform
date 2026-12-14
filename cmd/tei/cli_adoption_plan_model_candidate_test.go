package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/adoption"
	"tei/internal/core"
	"tei/internal/database/provider"
	"tei/internal/database/providers/sqlite"
	"tei/internal/environment"
)

// writeLegacySQLiteDatabase creates the legacy system's database: two tables
// with a foreign key, one of them already adopted by the test Workspace. The
// catalog, the columns and the foreign key all come from SQLite itself.
func writeLegacySQLiteDatabaseForCandidate(t *testing.T) string {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE customers (
			customer_id INTEGER PRIMARY KEY,
			customer_name TEXT NOT NULL
		);
		CREATE TABLE orders (
			order_id INTEGER PRIMARY KEY,
			customer_id INTEGER NOT NULL REFERENCES customers(customer_id),
			total NUMERIC
		);
	`); err != nil {
		t.Fatal(err)
	}
	return dsn
}

// observedSnapshotForCandidate reads the real catalog the way
// `tei db-introspect` reads it and writes the snapshot the plan reads.
func observedSnapshotForCandidate(t *testing.T, dsn string) string {
	t.Helper()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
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
	snapshot.Database = "sales_core"
	path := filepath.Join(t.TempDir(), "observed.json")
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestAdoptionPlanModelCandidateReportsTheProjectionPerObservedTable is the
// side-by-side answer the design doc asks for: the plan says per table where
// adoption stands, and this aspect says per table what TEI WOULD declare, from
// the SAME snapshot — no second connection, no second projection.
//
// The expectations are written by hand from the database above: customers has
// two attributes and a primary-key candidate; orders has three attributes, a
// primary-key candidate, and a relation to customers whose key pairs the
// child's customer_id with the parent's customer_id.
func TestAdoptionPlanModelCandidateReportsTheProjectionPerObservedTable(t *testing.T) {
	dsn := writeLegacySQLiteDatabaseForCandidate(t)
	observed := observedSnapshotForCandidate(t, dsn)
	// The SQLite-shaped Workspace: its mapping names main.customers, which is
	// what this catalog reports, so the plan calls the table modelled.
	root := writeSQLiteAdoptionWorkspace(t)

	var out bytes.Buffer
	code, err := adoptionPlanJSON(&out, root, pathList{observed}, "", "model-candidate", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		OK     bool                          `json:"ok"`
		Mode   string                        `json:"mode"`
		Result adoption.ModelCandidateReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not JSON: %v: %s", err, out.String())
	}
	if !envelope.OK || envelope.Mode != "model-candidate" {
		t.Fatalf("ok=%v mode=%q", envelope.OK, envelope.Mode)
	}
	report := envelope.Result

	if report.SchemaVersion != adoption.ModelCandidateSchemaVersion {
		t.Fatalf("schemaVersion=%q", report.SchemaVersion)
	}
	if report.Effect != "read-only" {
		t.Fatalf("effect=%q", report.Effect)
	}
	if report.Database != "sales_core" {
		t.Fatalf("database=%q", report.Database)
	}
	// The earlier catalog read used a real database, but this command reads
	// the saved file. It must not claim to have performed a live introspection.
	if report.Provenance.Source != "saved-schema-snapshot" {
		t.Fatalf("provenance source=%q, want saved-schema-snapshot", report.Provenance.Source)
	}
	if len(report.Tables) != 2 {
		t.Fatalf("tables=%d, want 2", len(report.Tables))
	}

	byTable := map[string]adoption.TableCandidate{}
	for _, row := range report.Tables {
		byTable[row.Table] = row
	}

	// customers is adopted in this Workspace: the candidate model is still
	// reported (it is what the projection derives, adopted or not), and the
	// plan's state travels with it.
	customers, ok := byTable["main.customers"]
	if !ok {
		t.Fatalf("main.customers missing: tables=%v", report.Tables)
	}
	if customers.State != adoption.CoverageModelled {
		t.Fatalf("customers state=%q, want modelled", customers.State)
	}
	if customers.Data == nil {
		t.Fatal("customers has no candidate model")
	}
	if len(customers.Data.Attributes) != 2 {
		t.Fatalf("customers attributes=%d, want 2", len(customers.Data.Attributes))
	}
	if len(customers.Data.CandidateKeys) != 1 {
		t.Fatalf("customers candidate keys=%d, want 1", len(customers.Data.CandidateKeys))
	}

	// orders is untouched: the candidate model is the answer to "what would TEI
	// declare", and the plan's candidate-only state travels with it.
	orders, ok := byTable["main.orders"]
	if !ok {
		t.Fatalf("main.orders missing: tables=%v", report.Tables)
	}
	if orders.State != adoption.CoverageCandidateOnly {
		t.Fatalf("orders state=%q, want candidate-only", orders.State)
	}
	if orders.Data == nil {
		t.Fatal("orders has no candidate model")
	}
	if len(orders.Data.Attributes) != 3 {
		t.Fatalf("orders attributes=%d, want 3", len(orders.Data.Attributes))
	}
	// The relation the foreign key proves, with the column pair it declares.
	if len(orders.Data.Relations) != 1 {
		t.Fatalf("orders relations=%d, want 1", len(orders.Data.Relations))
	}
	relation := orders.Data.Relations[0]
	if len(relation.Keys) != 1 {
		t.Fatalf("orders relation keys=%d, want 1", len(relation.Keys))
	}
	// The pair names the attributes the projection declared: the child's
	// customer_id and the parent's customer_id.
	if string(relation.Keys[0].SourceAttribute) != "main_orders_customer_id" {
		t.Fatalf("source attribute=%q", relation.Keys[0].SourceAttribute)
	}
	if string(relation.Keys[0].TargetAttribute) != "main_customers_customer_id" {
		t.Fatalf("target attribute=%q, want main_customers_customer_id", relation.Keys[0].TargetAttribute)
	}

	// Totals count what the projection could name.
	if report.Totals.Tables != 2 || report.Totals.Projected != 2 || report.Totals.NotProjected != 0 {
		t.Fatalf("totals=%+v", report.Totals)
	}
	if report.Totals.Attributes != 5 {
		t.Fatalf("attributes total=%d, want 5", report.Totals.Attributes)
	}
	if report.Totals.Relations != 1 {
		t.Fatalf("relations total=%d, want 1", report.Totals.Relations)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("authorityLimits is empty")
	}
}
