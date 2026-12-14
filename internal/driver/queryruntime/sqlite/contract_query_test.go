package sqlitequery_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/database"
	sqlquery "tei/internal/driver/queryruntime/sql"
	"tei/internal/driver/queryruntime/sqlite"
	"tei/internal/environment"
	"tei/internal/query"
	"tei/internal/realization"
)

// This is a real round trip: a Database Contract Query goes through the
// provider-neutral SQL Executor, binds its Contract inputs, and answers from
// rows that this test wrote into a real SQLite database. The expected values are
// written from the business meaning of the query (which row the input addresses)
// and from the database's own contents, not from the Runner's output.

func openContractDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`
		CREATE TABLE main.customers (
			customer_id INTEGER NOT NULL,
			customer_name TEXT NOT NULL,
			note TEXT,
			PRIMARY KEY (customer_id)
		);
		INSERT INTO main.customers(customer_id, customer_name, note) VALUES
			(1, 'Ana', 'first'),
			(2, 'Bob', NULL);
	`); err != nil {
		t.Fatalf("setting up the disposable SQLite schema failed: %v", err)
	}
	return db
}

func findCustomerExecutor(db *sql.DB) sqlquery.Executor {
	return sqlquery.Executor{
		Provider: environment.ProviderSQLite,
		Realizations: []realization.ContractQuerySQLRealization{{
			Target: realization.ContractQueryTarget{
				Database: "sales_core",
				Contract: "sales_core.customer",
				Query:    "find_by_id",
			},
			Provider: environment.ProviderSQLite,
			// The query names its parameters the way a SQLite realization would.
			// `:customer_id` appears once here; the repeated-name case is covered
			// by the binding test, which pins it against the driver's own answer.
			Source: `SELECT customer_id, customer_name, note FROM main.customers WHERE customer_id = :customer_id`,
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "customer_id"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "customer_id", Attribute: "customer.customer.customer_id"},
				{Column: "customer_name", Attribute: "customer.customer.name"},
				{Column: "note", Attribute: "customer.customer.note"},
			},
		}},
		Runner: sqlitequery.Runner{DB: db},
	}
}

func findCustomerContract() database.QueryContract {
	return database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
}

func findCustomerTarget() realization.ContractQueryTarget {
	return realization.ContractQueryTarget{
		Database: "sales_core",
		Contract: "sales_core.customer",
		Query:    "find_by_id",
	}
}

// TestTheSQLiteContractQueryAnswersFromARealDatabase is the whole path in one
// test: Contract input -> physical parameter -> native SQL -> a row from SQLite.
//
// The expectation is that input `id=1` addresses the row whose name is "Ana",
// which this test inserted. If the parameter were bound to the wrong name, or the
// placeholder were not bound at all, the answer would be the other row or a
// driver error 窶・neither of which is "Ana".
func TestTheSQLiteContractQueryAnswersFromARealDatabase(t *testing.T) {
	db := openContractDB(t)
	executor := findCustomerExecutor(db)

	result, err := executor.ExecuteContractQuery(
		context.Background(),
		findCustomerTarget(),
		findCustomerContract(),
		map[string]any{"id": int64(1)},
	)
	if err != nil {
		t.Fatalf("the Contract Query failed against a real SQLite database: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("rows=%#v, want exactly the one row input id=1 addresses", result.Rows)
	}
	// The attribute the realization declared for `customer_name` is what carries
	// the answer, so the check is on the mapped value and not on the raw column.
	name, ok := result.Rows[0].Attributes["customer.customer.name"]
	if !ok {
		t.Fatalf("the mapped row does not carry customer.customer.name: %#v", result.Rows[0].Attributes)
	}
	if name != "Ana" {
		t.Fatalf("customer_name=%v, want \"Ana\": %#v", name, result.Rows[0].Attributes)
	}
}

// TestTheSQLiteContractQueryBindsARepeatedParameter checks that a realization
// which names one parameter twice still answers from one value.
//
// A realization may reuse a parameter instead of declaring two; SQLite binds
// every occurrence to the value supplied for that name (measured on 3.46.0).
// The check is on the answer: a range query that reads the same name twice
// returns both rows only if both occurrences were bound.
func TestTheSQLiteContractQueryBindsARepeatedParameter(t *testing.T) {
	db := openContractDB(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderSQLite,
		Realizations: []realization.ContractQuerySQLRealization{{
			Target: realization.ContractQueryTarget{
				Database: "sales_core",
				Contract: "sales_core.customer",
				Query:    "find_by_id",
			},
			Provider: environment.ProviderSQLite,
			Source:   `SELECT customer_id, customer_name, note FROM main.customers WHERE customer_id >= :low AND customer_id <= :low`,
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "low"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "customer_id", Attribute: "customer.customer.customer_id"},
				{Column: "customer_name", Attribute: "customer.customer.name"},
				{Column: "note", Attribute: "customer.customer.note"},
			},
		}},
		Runner: sqlitequery.Runner{DB: db},
	}

	result, err := executor.ExecuteContractQuery(
		context.Background(),
		findCustomerTarget(),
		findCustomerContract(),
		map[string]any{"id": int64(2)},
	)
	if err != nil {
		t.Fatalf("a realization that reuses one parameter failed: %v", err)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("rows=%#v, want the one row customer_id >= 2 and <= 2", result.Rows)
	}
}

// TestTheSQLiteContractQueryReportsADriverRefusal checks that a SQL error reaches
// the caller as a failure rather than as an empty result.
func TestTheSQLiteContractQueryReportsADriverRefusal(t *testing.T) {
	db := openContractDB(t)
	executor := sqlquery.Executor{
		Provider: environment.ProviderSQLite,
		Realizations: []realization.ContractQuerySQLRealization{{
			Target: realization.ContractQueryTarget{
				Database: "sales_core",
				Contract: "sales_core.customer",
				Query:    "find_by_id",
			},
			Provider: environment.ProviderSQLite,
			Source:   `SELECT customer_id FROM main.no_such_table WHERE customer_id = :customer_id`,
			Inputs: []realization.ContractQueryInputParameterMapping{
				{Input: "id", Parameter: "customer_id"},
			},
			ResultColumns: []query.ResultColumnMapping{
				{Column: "customer_id", Attribute: "customer.customer.customer_id"},
			},
		}},
		Runner: sqlitequery.Runner{DB: db},
	}

	_, err := executor.ExecuteContractQuery(
		context.Background(),
		findCustomerTarget(),
		findCustomerContract(),
		map[string]any{"id": int64(1)},
	)
	if err == nil {
		t.Fatal("a missing table was answered instead of reported")
	}
	if !strings.Contains(err.Error(), "no_such_table") {
		t.Fatalf("the failure does not carry the database's own message: %v", err)
	}
}

// TestTheSQLiteContractQueryRefusesAValueTheQueryDoesNotRead checks that a
// physical parameter the realization does not declare is refused before the
// database is asked.
//
// The SQL Executor maps Contract inputs through the realization's declared
// Inputs, so a caller cannot invent a parameter name; this test pins the layer
// below it, where the binding is what refuses a supplied name the SQL never
// reads.
func TestTheSQLiteContractQueryRefusesAValueTheQueryDoesNotRead(t *testing.T) {
	db := openContractDB(t)
	runner := sqlitequery.Runner{DB: db}
	_, err := runner.ExecuteSQL(context.Background(), `SELECT 1 AS one`, map[string]any{"unused": int64(1)})
	if err == nil {
		t.Fatal("a value the query does not read was accepted")
	}
	if !strings.Contains(err.Error(), "unused") {
		t.Fatalf("the refusal does not name the unused parameter: %v", err)
	}
}
