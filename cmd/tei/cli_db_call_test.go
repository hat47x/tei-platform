package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
)

func dbCallWorldFixture() ir.World {
	query := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	return ir.World{
		Databases: []database.Database{{
			ID: "master_data",
			Contracts: []database.Contract{{
				ID:      "master_data.customer",
				Version: database.ContractVersion{Major: 1, Minor: 0},
				Queries: []database.QueryContract{query},
			}},
		}},
		ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{{
			Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"},
			Provider: environment.ProviderPostgres,
			Form:     realization.DBExecutionFormDatabaseFunction,
			Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		}},
	}
}

// TestDBCallSchemaVersionIsPinned fixes the answer schema the moment a consumer
// starts reading it: the literal is named here so the repository's schema
// coverage check sees a test rather than an unreferenced contract.
func TestDBCallSchemaVersionIsPinned(t *testing.T) {
	if DBCallSchemaVersion != "tei.cli.db-call/v0" {
		t.Fatalf("db-call schema version changed: %q", DBCallSchemaVersion)
	}
}

func TestDBCallResolvesOneDeclaredTargetAndForm(t *testing.T) {
	world := dbCallWorldFixture()
	contractID := contractIDForDBCall(world, "master_data", "find_by_id")
	if contractID != "master_data.customer" {
		t.Fatalf("contract resolution changed: %q", contractID)
	}
	if contractIDForDBCall(world, "master_data", "missing") != "" {
		t.Fatalf("an undeclared query resolved to a contract")
	}
	ambiguous := dbCallWorldFixture()
	ambiguous.Databases[0].Contracts[0].Queries = append(
		ambiguous.Databases[0].Contracts[0].Queries,
		ambiguous.Databases[0].Contracts[0].Queries[0])
	if contractIDForDBCall(ambiguous, "master_data", "find_by_id") != "" {
		t.Fatalf("a duplicated query resolved to one contract")
	}

	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	contract, err := contractForDBCall(world, target)
	if err != nil {
		t.Fatalf("contract lookup failed: %v", err)
	}
	if contract.Name != "find_by_id" {
		t.Fatalf("the wrong contract signature was returned: %#v", contract)
	}
	if _, err := contractForDBCall(world, realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.missing", Query: "find_by_id"}); err == nil {
		t.Fatalf("a missing contract was accepted")
	}

	if _, err := callableRealizationForDBCall(world, target, environment.ProviderPostgres); err != nil {
		t.Fatalf("the declared function was not resolvable: %v", err)
	}
	if _, err := callableRealizationForDBCall(world, target, environment.ProviderSQLite); err == nil {
		t.Fatalf("a provider with no callable realization was accepted")
	}
	procedure := world.ContractQueryCallableRealizations[0]
	procedure.Form = realization.DBExecutionFormStoredProcedure
	procedure.Callable.Name = "read_customer"
	world.ContractQueryCallableRealizations = append(world.ContractQueryCallableRealizations, procedure)
	selected, err := callableRealizationForDBCall(world, target, environment.ProviderPostgres)
	if err != nil || selected.Callable.Name != "find_customer" {
		t.Fatalf("db-call must select the function despite a procedure declaration: %#v %v", selected, err)
	}
	world.ContractQueryCallableRealizations = []realization.ContractQueryCallableRealization{procedure}
	if _, err := callableRealizationForDBCall(world, target, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), "database-function") {
		t.Fatalf("procedure-only declaration was not refused before connecting: %v", err)
	}
	ambiguousCallable := dbCallWorldFixture()
	ambiguousCallable.ContractQueryCallableRealizations = append(
		ambiguousCallable.ContractQueryCallableRealizations,
		ambiguousCallable.ContractQueryCallableRealizations[0])
	if _, err := callableRealizationForDBCall(ambiguousCallable, target, environment.ProviderPostgres); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("two callable realizations for one pair were accepted: %v", err)
	}
}

func TestDBCallInputsAreAJSONObject(t *testing.T) {
	root := t.TempDir()
	good := filepath.Join(root, "good.json")
	if err := os.WriteFile(good, []byte(`{"id": 42, "note": null}`), 0o644); err != nil {
		t.Fatalf("cannot write the input fixture: %v", err)
	}
	inputs, err := readDBCallInputs(good)
	if err != nil {
		t.Fatalf("a JSON object input was refused: %v", err)
	}
	if inputs["id"] != int64(42) || inputs["note"] != nil {
		t.Fatalf("inputs changed: %#v", inputs)
	}

	if empty, err := readDBCallInputs(""); err != nil || len(empty) != 0 {
		t.Fatalf("an omitted input file must mean no inputs: %#v %v", empty, err)
	}

	bad := filepath.Join(root, "bad.json")
	if err := os.WriteFile(bad, []byte(`[1, 2, 3]`), 0o644); err != nil {
		t.Fatalf("cannot write the bad input fixture: %v", err)
	}
	if _, err := readDBCallInputs(bad); err == nil {
		t.Fatalf("a JSON array was accepted as inputs")
	}
	if _, err := readDBCallInputs(filepath.Join(root, "absent.json")); err == nil {
		t.Fatalf("an absent input file was accepted")
	}
}

func TestDBCallCommandRefusesMissingArgumentsBeforeConnecting(t *testing.T) {
	cases := []struct {
		name string
		run  func() error
		want string
	}{
		{"missing workspace", func() error { return runDBCallCommand("", "master_data", "find_by_id", "", "", "") }, "-workspace"},
		{"missing database", func() error { return runDBCallCommand("somewhere", "", "find_by_id", "", "", "") }, "-database"},
		{"missing query", func() error { return runDBCallCommand("somewhere", "master_data", "", "", "", "") }, "-query"},
		{"unsupported provider", func() error { return runDBCallCommand("somewhere", "master_data", "find_by_id", "sqlite", "", "") }, "PostgreSQL"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.run()
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("expected an argument refusal naming %q, got %v", testCase.want, err)
			}
		})
	}
}

// TestDBCallReadsAndRefusesAWriteThroughReadOnlyTransaction is the real
// PostgreSQL acceptance of the CLI entry: one declared function is called
// read-only through the same runner and mapping the product path uses, and a
// function that tries to write is refused by the server-enforced read-only
// transaction. The expected row is written from the seed.
func TestDBCallReadsAndRefusesAWriteThroughReadOnlyTransaction(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-call real PostgreSQL read was not run")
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

	const schema = "tei_db_call_slice"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace')",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = $1 $$",
		"CREATE PROCEDURE " + schema + ".read_customer(p_customer_id bigint) LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'procedure must not execute'; END; $$",
		"CREATE FUNCTION " + schema + ".write_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE plpgsql VOLATILE AS $$ BEGIN INSERT INTO " + schema + ".customer (customer_id, name) VALUES (900, 'Writer'); RETURN QUERY SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = 42; END $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the db-call fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the db-call schema: %v", err)
		}
	}()

	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), `contract master_data.customer v1.0 {
    query find_by_id {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
    query attempt_write {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    function postgres "%s.find_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "attempt-write.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query attempt_write
    function postgres "%s.write_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-id-procedure.tei"), fmt.Sprintf(`contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query find_by_id
    procedure postgres "%s.read_customer"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	inputPath := filepath.Join(root, "inputs.json")
	writeDBRealizationFixture(t, inputPath, `{"id": 42}`)

	previousDSN, hadDSN := os.LookupEnv("TEI_DB_CALL_PG_DSN")
	if err := os.Setenv("TEI_DB_CALL_PG_DSN", dsn); err != nil {
		t.Fatalf("cannot set the db-call DSN for the test: %v", err)
	}
	defer func() {
		if hadDSN {
			_ = os.Setenv("TEI_DB_CALL_PG_DSN", previousDSN)
			return
		}
		_ = os.Unsetenv("TEI_DB_CALL_PG_DSN")
	}()

	outPath := filepath.Join(root, "call.json")
	if err := runDBCallCommand(root, "master_data", "find_by_id", "postgres", inputPath, outPath); err != nil {
		t.Fatalf("db-call failed on a readable declared function: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the db-call answer was not written: %v", err)
	}
	var surface struct {
		SchemaVersion string           `json:"schemaVersion"`
		Effect        string           `json:"effect"`
		Rows          []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-call answer is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != DBCallSchemaVersion || surface.Effect != "read-only" {
		t.Fatalf("the db-call envelope changed: %#v", surface)
	}
	if len(surface.Rows) != 1 {
		t.Fatalf("the declared function returned %d rows, want 1", len(surface.Rows))
	}
	if surface.Rows[0]["customer.customer.customer_id"] != float64(42) || surface.Rows[0]["customer.customer.name"] != "Ada" {
		t.Fatalf("the mapped row is not the seeded one: %#v", surface.Rows[0])
	}

	// The write attempt is refused by the read-only transaction, and the table
	// keeps the two seeded rows: the refusal is observed in the database, not
	// only in the command's error string.
	err = runDBCallCommand(root, "master_data", "attempt_write", "postgres", inputPath, filepath.Join(root, "write.json"))
	if err == nil {
		t.Fatalf("a writing function was accepted through the read-only command")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+schema+".customer").Scan(&count); err != nil {
		t.Fatalf("independent row count failed: %v", err)
	}
	if count != 2 {
		t.Fatalf("the read-only transaction still wrote rows: count=%d", count)
	}
}
