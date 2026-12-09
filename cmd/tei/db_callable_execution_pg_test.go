package main

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"tei/internal/database"
	"tei/internal/driver/queryresult"
	postgresquery "tei/internal/driver/queryruntime/postgres"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

// TestCallableFunctionReadsRealPostgresThroughTheComposedExecutor is the
// real-database acceptance of the database-function form: a declared function
// realization is composed by the product executor composition, the PostgreSQL
// function is called by the same SQL runner native SQL uses, and the raw result
// is mapped to Semantic rows.
//
// The expected values are written from the seed below, not from the command's
// output. A second, independent SQL query reads the seeded row back, so the
// function's answer is not taken as its own evidence.
func TestCallableFunctionReadsRealPostgresThroughTheComposedExecutor(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the callable real PostgreSQL read was not run")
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
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	const schema = "tei_callable_slice"
	if _, err := db.ExecContext(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Fatalf("cannot clear the callable test schema: %v", err)
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the callable test schema: %v", err)
		}
	}()

	// The seed and the function are written here. The expected answers below
	// come from this seed: 42 -> "Ada", 43 -> "Grace", and no row for 999.
	setup := []string{
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Grace')",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) " +
			"LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.customer_id = $1 $$",
	}
	for _, statement := range setup {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the callable fixture: %v", err)
		}
	}

	target := realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_by_id"}
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	realizationDef := realization.ContractQueryCallableRealization{
		Target:   target,
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: schema, Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "p_customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "customer_id", Attribute: "customer.customer.customer_id"},
			{Column: "name", Attribute: "customer.customer.name"},
		},
	}
	world := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{realizationDef}}
	binding := realization.ContractQueryExecutorBinding{
		Environment: "development",
		Instance:    "master_data.dev",
		Target:      target,
		Executor:    "database.query.postgres",
		Form:        realization.DBExecutionFormDatabaseFunction,
	}

	executor, err := composeContractQueryExecutor(world, binding, environment.ProviderPostgres, postgresquery.Runner{DB: db})
	if err != nil {
		t.Fatalf("the database-function form did not compose: %v", err)
	}
	result, err := executor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(42)})
	if err != nil {
		t.Fatalf("the composed executor could not call the real function: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("the real function returned %d rows, want 1", len(result.Rows))
	}
	if result.Rows[0].Attributes["customer.customer.customer_id"] != int64(42) {
		t.Fatalf("the mapped customer id is not the seeded one: %#v", result.Rows[0].Attributes)
	}
	if result.Rows[0].Attributes["customer.customer.name"] != "Ada" {
		t.Fatalf("the mapped name is not the seeded one: %#v", result.Rows[0].Attributes)
	}

	// Independent read of the same seeded row: the function's answer above is
	// not the only evidence that the database holds this value.
	var name string
	if err := db.QueryRowContext(ctx, "SELECT name FROM "+schema+".customer WHERE customer_id = 42").Scan(&name); err != nil {
		t.Fatalf("independent read of the seeded row failed: %v", err)
	}
	if name != "Ada" {
		t.Fatalf("the seeded row changed under the test: name=%q", name)
	}

	// A missing key is a normal zero-row answer for a zero-or-one Contract, not
	// an execution error.
	missing, err := executor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(999)})
	if err != nil {
		t.Fatalf("a missing key became an execution error: %v", err)
	}
	if len(missing.Rows) != 0 {
		t.Fatalf("a missing key returned rows: %#v", missing.Rows)
	}

	// The physical parameter name is the function's argument name: a
	// declaration that renames it must fail against the database instead of
	// being silently bound by position. This is the negative half that a
	// synthetic runner cannot prove.
	renamed := realizationDef
	renamed.Inputs = []realization.ContractQueryInputParameterMapping{{Input: "id", Parameter: "customer_id"}}
	renamedWorld := ir.World{ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{renamed}}
	renamedExecutor, err := composeContractQueryExecutor(renamedWorld, binding, environment.ProviderPostgres, postgresquery.Runner{DB: db})
	if err != nil {
		t.Fatalf("the renamed-parameter realization did not compose: %v", err)
	}
	_, err = renamedExecutor.ExecuteContractQuery(ctx, target, contract, map[string]any{"id": int64(42)})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "find_customer") {
		t.Fatalf("a wrong physical parameter name was accepted by the database: %v", err)
	}
}

var _ = queryresult.RawResult{}
