package postgresquery

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database"
	callablequery "tei/internal/driver/queryruntime/callable"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

// TestDatabaseFunctionCallPostgresIntegration calls a DECLARED
// PostgreSQL database function through the callable path against a real
// server. Until now the only expectation for this path was the rendered call
// text: a string test cannot tell a correct function call from one the server
// refuses, and nothing checked that the declared IN parameters actually reach
// the function body.
func TestDatabaseFunctionCallPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEI_FUNCTION_CALL_PG_DSN")
	if dsn == "" {
		t.Skip("database function real-PostgreSQL call NOT RUN: TEI_FUNCTION_CALL_PG_DSN unset")
	}
	if os.Getenv("TEI_FUNCTION_CALL_PG_CONFIRM_ISOLATED") != "tei_function_call_e2e" {
		t.Fatal("refusing to create the function fixture without explicit disposable database confirmation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize PostgreSQL driver")
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	db.SetMaxOpenConns(1)
	var dbName string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&dbName); err != nil ||
		dbName != "tei_function_call_e2e" {
		t.Fatalf("refusing to create fixture in unexpected database: %q", dbName)
	}
	if _, err := db.ExecContext(ctx, `
		DROP SCHEMA IF EXISTS customer_api CASCADE;
		CREATE SCHEMA customer_api;
		CREATE TABLE customer_api.customers (customer_id text PRIMARY KEY, tenant_code text NOT NULL, name text NOT NULL);
		INSERT INTO customer_api.customers (customer_id, tenant_code, name) VALUES
			('C1', 'T1', 'Alice'), ('C2', 'T1', 'Bob'), ('C3', 'T2', 'Carol');
		CREATE FUNCTION customer_api.find_customer(customer_id text, tenant_code text)
			RETURNS TABLE (found_id text, found_name text)
			LANGUAGE sql
			AS $$
				SELECT c.customer_id, c.name
				FROM customer_api.customers c
				WHERE c.customer_id = find_customer.customer_id AND c.tenant_code = find_customer.tenant_code
			$$;
	`); err != nil {
		t.Fatalf("cannot create the declared function: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := db.ExecContext(cleanupCtx, "DROP SCHEMA IF EXISTS customer_api CASCADE"); err != nil {
			t.Errorf("drop fixture schema: %v", err)
		}
	})

	// The declaration names the function, its IN parameters and the result
	// columns; the body is the database's, not this test's.
	realizationDef := realization.ContractQueryCallableRealization{
		Target:   realization.ContractQueryTarget{Database: "master_data", Contract: "master_data.customer", Query: "find_customer"},
		Provider: environment.ProviderPostgres,
		Form:     realization.DBExecutionFormDatabaseFunction,
		Callable: realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
			{Input: "tenant", Parameter: "tenant_code"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "found_id", Attribute: "customer.customer.customer_id"},
			{Column: "found_name", Attribute: "customer.customer.name"},
		},
	}
	callableRunner := CallableRunner{Runner: Runner{DB: db}}
	raw, err := callableRunner.ExecuteCallable(ctx, realizationDef, map[string]any{
		"customer_id": "C2",
		"tenant_code": "T1",
	})
	if err != nil {
		t.Fatalf("ExecuteCallable error: %v", err)
	}
	if len(raw.Result.Columns) != 2 || raw.Result.Columns[0] != "found_id" || raw.Result.Columns[1] != "found_name" {
		t.Fatalf("columns=%v, want [found_id found_name]", raw.Result.Columns)
	}
	if len(raw.Result.Rows) != 1 {
		t.Fatalf("rows=%d, want exactly the one matching customer", len(raw.Result.Rows))
	}
	if len(raw.Result.Rows[0]) != 2 {
		t.Fatalf("row width=%d, want 2", len(raw.Result.Rows[0]))
	}
	if got := raw.Result.Rows[0][0]; got != "C2" {
		t.Fatalf("found id=%v, want C2 (the declared parameter did not reach the function)", got)
	}
	if got := raw.Result.Rows[0][1]; got != "Bob" {
		t.Fatalf("found name=%v, want Bob", got)
	}

	// A different declared parameter must reach the body: the tenant narrows
	// the answer, so the function call is not ignoring its second argument.
	second, err := callableRunner.ExecuteCallable(ctx, realizationDef, map[string]any{
		"customer_id": "C2",
		"tenant_code": "T2",
	})
	if err != nil {
		t.Fatalf("ExecuteCallable (second call) error: %v", err)
	}
	if len(second.Result.Columns) != 2 || second.Result.Columns[0] != "found_id" || second.Result.Columns[1] != "found_name" {
		t.Fatalf("empty result columns=%v, want [found_id found_name]", second.Result.Columns)
	}
	if len(second.Result.Rows) != 0 {
		t.Fatalf("rows=%d with the wrong tenant, want 0", len(second.Result.Rows))
	}

	// Use the same real provider through the contract boundary, not just
	// the physical parameter map. The logical input names intentionally
	// differ from the function's parameter names.
	contract := database.QueryContract{
		Name: "find_customer",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
			{Name: "tenant", Type: "customer.tenant_code"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	executor := callablequery.Executor{
		Provider:     environment.ProviderPostgres,
		Form:         realization.DBExecutionFormDatabaseFunction,
		Realizations: []realization.ContractQueryCallableRealization{realizationDef},
		Runner:       callableRunner,
	}
	for _, tc := range []struct {
		name, id, tenant, wantName string
	}{
		{"first_tenant", "C2", "T1", "Bob"},
		{"second_tenant", "C3", "T2", "Carol"},
		{"wrong_tenant", "C2", "T2", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := executor.ExecuteContractQuery(ctx, realizationDef.Target, contract, map[string]any{
				"id": tc.id, "tenant": tc.tenant,
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantName == "" {
				if len(result.Rows) != 0 {
					t.Fatalf("wrong tenant returned %d rows", len(result.Rows))
				}
				return
			}
			if len(result.Rows) != 1 {
				t.Fatalf("rows=%d, want 1", len(result.Rows))
			}
			attrs := result.Rows[0].Attributes
			if len(attrs) != 2 || attrs["customer.customer.customer_id"] != tc.id ||
				attrs["customer.customer.name"] != tc.wantName {
				t.Fatalf("semantic result=%v, want %s/%s", attrs, tc.id, tc.wantName)
			}
		})
	}
	if _, err := executor.ExecuteContractQuery(ctx, realizationDef.Target, contract, map[string]any{"id": "C2"}); err == nil {
		t.Fatal("missing logical tenant input must be refused")
	}

	var _ callablequery.Runner = callableRunner
}
