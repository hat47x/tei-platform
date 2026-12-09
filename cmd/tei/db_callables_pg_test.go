package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDBCallablesListsExistingRoutinesOnRealPostgres is the real-database
// acceptance of the discovery entry: a schema with one function and one
// procedure is listed read-only with the catalog's argument and result text,
// the rowset flag, the volatility and the declarable form. The expected values
// are written from the fixture, not from the command's output.
func TestDBCallablesListsExistingRoutinesOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-callables real PostgreSQL run was not run")
	}
	confirm := os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED")
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if confirm == "" || confirm != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q, confirmation %q", databaseName, confirm)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx := context.Background()

	const schema = "tei_callables_slice"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text $$",
		"CREATE PROCEDURE " + schema + ".maintain() LANGUAGE plpgsql AS $$ BEGIN NULL; END $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the db-callables fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the db-callables schema: %v", err)
		}
	}()

	previousDSN, hadDSN := os.LookupEnv("TEI_DB_CALL_PG_DSN")
	if err := os.Setenv("TEI_DB_CALL_PG_DSN", dsn); err != nil {
		t.Fatalf("cannot set the db-callables DSN for the test: %v", err)
	}
	defer func() {
		if hadDSN {
			_ = os.Setenv("TEI_DB_CALL_PG_DSN", previousDSN)
			return
		}
		_ = os.Unsetenv("TEI_DB_CALL_PG_DSN")
	}()

	outPath := filepath.Join(t.TempDir(), "callables.json")
	if err := runDBCallablesCommand(schema, "", false, outPath); err != nil {
		t.Fatalf("db-callables failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the db-callables answer was not written: %v", err)
	}
	var surface struct {
		SchemaVersion   string            `json:"schemaVersion"`
		Effect          string            `json:"effect"`
		SchemaFilter    string            `json:"schemaFilter"`
		Assets          []dbCallableAsset `json:"assets"`
		Counts          dbCallablesCounts `json:"counts"`
		AuthorityLimits []string          `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-callables answer is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != DBCallablesSchemaVersion || surface.Effect != "read-only" {
		t.Fatalf("the db-callables envelope changed: %#v", surface)
	}
	if surface.SchemaFilter != schema {
		t.Fatalf("the schema filter was not echoed: %#v", surface)
	}
	if len(surface.Assets) != 2 {
		t.Fatalf("assets = %d, want 2: %#v", len(surface.Assets), surface.Assets)
	}
	if surface.Counts.Functions != 1 || surface.Counts.Procedures != 1 || surface.Counts.RowsetRoutines != 1 {
		t.Fatalf("counts changed: %#v", surface.Counts)
	}
	byIdentity := map[string]dbCallableAsset{}
	for _, asset := range surface.Assets {
		byIdentity[asset.Identity] = asset
	}
	function, ok := byIdentity[schema+".find_customer"]
	if !ok {
		t.Fatalf("the seeded function is not listed: %#v", surface.Assets)
	}
	if function.Kind != "function" || function.DeclarableForm != "database-function" {
		t.Fatalf("function kind/form changed: %#v", function)
	}
	if !function.ReturnsRowset || function.Volatility != "stable" {
		t.Fatalf("function rowset/volatility changed: %#v", function)
	}
	if !strings.Contains(function.Arguments, "p_customer_id bigint") || !strings.Contains(function.Result, "customer_id") {
		t.Fatalf("catalog text changed: %#v", function)
	}
	procedure, ok := byIdentity[schema+".maintain"]
	if !ok {
		t.Fatalf("the seeded procedure is not listed: %#v", surface.Assets)
	}
	if procedure.Kind != "procedure" || procedure.DeclarableForm != "stored-procedure" {
		t.Fatalf("procedure kind/form changed: %#v", procedure)
	}
	if !strings.Contains(procedure.ReuseNote, "does not return a rowset") {
		t.Fatalf("the procedure reuse note changed: %#v", procedure)
	}
	if len(surface.AuthorityLimits) == 0 {
		t.Fatalf("the answer states no authority limits")
	}
}
