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
)

// TestDBCallBindsTypedDecimalInputOnRealPostgres is the real-database acceptance
// of std.decimal inputs: the exact decimal spelling the caller writes reaches a
// numeric parameter of an existing function. A JSON number (a binary float) is
// refused before the command connects, because the product rule passes decimals
// as text.
func TestDBCallBindsTypedDecimalInputOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_DB_CALL_PG_DSN")
	if dsn == "" {
		dsn = os.Getenv("TEI_VIEW_PG_DSN")
	}
	if dsn == "" {
		t.Skip("TEI_DB_CALL_PG_DSN and TEI_VIEW_PG_DSN are unset; the typed-decimal run was not run")
	}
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

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsed.Path, "/")
	if databaseName == "" || os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	ctx := context.Background()

	const schema = "tei_db_call_decimal"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".invoice (invoice_id bigint PRIMARY KEY, amount numeric(12,2) NOT NULL, label text NOT NULL)",
		"INSERT INTO " + schema + ".invoice (invoice_id, amount, label) VALUES (1, 123.45, 'one'), (2, 0.01, 'two')",
		"CREATE FUNCTION " + schema + ".find_invoice_by_amount(p_amount numeric(12,2)) RETURNS TABLE (invoice_id bigint, label text) LANGUAGE sql STABLE AS $$ SELECT i.invoice_id, i.label FROM " + schema + ".invoice i WHERE i.amount = $1 $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the typed-decimal fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the typed-decimal schema: %v", err)
		}
	}()

	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "invoice.tei"), `contract master_data.invoice v1.0 {
    query find_by_amount {
        input amount type std.decimal
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-amount.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.invoice
    query find_by_amount
    function postgres "%s.find_invoice_by_amount"
    input amount -> p_amount
    result {
        column invoice_id -> customer.customer.customer_id
        column label -> customer.customer.name
    }
}
`, schema))
	goodInput := filepath.Join(root, "good-decimal.json")
	writeDBRealizationFixture(t, goodInput, `{"amount": "123.45"}`)
	floatInput := filepath.Join(root, "float-decimal.json")
	writeDBRealizationFixture(t, floatInput, `{"amount": 123.45}`)
	exponentInput := filepath.Join(root, "exponent-decimal.json")
	writeDBRealizationFixture(t, exponentInput, `{"amount": "1e5"}`)

	outPath := filepath.Join(root, "call.json")
	if err := runDBCallCommand(root, "master_data", "find_by_amount", "postgres", goodInput, outPath); err != nil {
		t.Fatalf("db-call failed on a typed decimal input: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the db-call answer was not written: %v", err)
	}
	var surface struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-call answer is not valid JSON: %v", err)
	}
	if len(surface.Rows) != 1 {
		t.Fatalf("the decimal input returned %d rows, want 1", len(surface.Rows))
	}
	if surface.Rows[0]["customer.customer.customer_id"] != float64(1) || surface.Rows[0]["customer.customer.name"] != "one" {
		t.Fatalf("the mapped row is not the seeded one: %#v", surface.Rows[0])
	}

	// Independent read: the same exact decimal spelling selects this row.
	var label string
	if err := db.QueryRowContext(ctx, "SELECT label FROM "+schema+".invoice WHERE amount = 123.45").Scan(&label); err != nil {
		t.Fatalf("independent decimal read failed: %v", err)
	}
	if label != "one" {
		t.Fatalf("the seeded decimal row changed: %q", label)
	}

	for _, testCase := range []struct {
		name string
		path string
		want string
	}{
		{"binary float", floatInput, "std.decimal"},
		{"exponent spelling", exponentInput, "std.decimal"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			err := runDBCallCommand(root, "master_data", "find_by_amount", "postgres", testCase.path, filepath.Join(root, "bad.json"))
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("a wrong decimal spelling was accepted: %v", err)
			}
		})
	}
}
