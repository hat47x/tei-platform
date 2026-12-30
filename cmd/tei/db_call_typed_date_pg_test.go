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

// TestDBCallBindsTypedDateInputOnRealPostgres is the real-database acceptance of
// typed Contract inputs: a std.date input is converted to a date instant and the
// declared function receives it, while a non-date spelling is refused before the
// command connects. The expected row comes from the seed.
func TestDBCallBindsTypedDateInputOnRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-call typed-date run was not run")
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

	const schema = "tei_db_call_date"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL, ordered_on date NOT NULL)",
		"INSERT INTO " + schema + ".customer (customer_id, name, ordered_on) VALUES (42, 'Ada', '2026-12-09'), (43, 'Grace', '2026-12-10')",
		"CREATE FUNCTION " + schema + ".find_customer_on(p_ordered_on date) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM " + schema + ".customer c WHERE c.ordered_on = $1 $$",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the typed-date fixture: %v", err)
		}
	}
	// Returns Grace only when the argument arrives as SQL NULL, so the row
	// below is evidence that the explicit null reached the function.
	if _, err := db.ExecContext(ctx, "CREATE FUNCTION "+schema+".find_customer_optional(p_ordered_on date) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT c.customer_id, c.name FROM "+schema+".customer c WHERE ($1 IS NULL AND c.customer_id = 43) OR c.ordered_on = $1 $$"); err != nil {
		t.Fatalf("cannot prepare the optional-date function: %v", err)
	}
	defer func() {
		if _, err := db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("could not drop the typed-date schema: %v", err)
		}
	}()

	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), `contract master_data.customer v1.0 {
    query find_by_day {
        input ordered_on type std.date
        result customer.customer zero-or-one
    }
    query find_by_optional_day {
        input ordered_on type std.date optional
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-day.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_day
    function postgres "%s.find_customer_on"
    input ordered_on -> p_ordered_on
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "find-by-optional-day.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_by_optional_day
    function postgres "%s.find_customer_optional"
    input ordered_on -> p_ordered_on
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	goodInput := filepath.Join(root, "good-date.json")
	writeDBRealizationFixture(t, goodInput, `{"ordered_on": "2026-12-09"}`)
	badInput := filepath.Join(root, "bad-date.json")
	writeDBRealizationFixture(t, badInput, `{"ordered_on": "2026/12/09"}`)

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
	if err := runDBCallCommand(root, "master_data", "find_by_day", "postgres", goodInput, outPath); err != nil {
		t.Fatalf("db-call failed on a typed date input: %v", err)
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
		t.Fatalf("the date input returned %d rows, want 1", len(surface.Rows))
	}
	if surface.Rows[0]["customer.customer.customer_id"] != float64(42) || surface.Rows[0]["customer.customer.name"] != "Ada" {
		t.Fatalf("the mapped row is not the seeded one: %#v", surface.Rows[0])
	}

	// Independent read of the seeded date: the function's answer is not the
	// only evidence that this date holds this row.
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+schema+".customer WHERE ordered_on = '2026-12-09'").Scan(&count); err != nil {
		t.Fatalf("independent date read failed: %v", err)
	}
	if count != 1 {
		t.Fatalf("the seeded date holds %d rows, want 1", count)
	}

	// An explicit null leaves an optional input out: it passes the typed
	// conversion and reaches the function as SQL NULL. A required input
	// refuses the same file.
	nullInput := filepath.Join(root, "null-date.json")
	writeDBRealizationFixture(t, nullInput, `{"ordered_on": null}`)
	nullOut := filepath.Join(root, "null-call.json")
	if err := runDBCallCommand(root, "master_data", "find_by_optional_day", "postgres", nullInput, nullOut); err != nil {
		t.Fatalf("db-call refused an explicit null for an optional input: %v", err)
	}
	encoded, err = os.ReadFile(nullOut)
	if err != nil {
		t.Fatalf("the db-call answer was not written: %v", err)
	}
	surface.Rows = nil
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the db-call answer is not valid JSON: %v", err)
	}
	if len(surface.Rows) != 1 || surface.Rows[0]["customer.customer.name"] != "Grace" {
		t.Fatalf("the function did not receive SQL NULL: %#v", surface.Rows)
	}
	err = runDBCallCommand(root, "master_data", "find_by_day", "postgres", nullInput, filepath.Join(root, "required-null-call.json"))
	if err == nil || !strings.Contains(err.Error(), "ordered_on is required") {
		t.Fatalf("a required input accepted an explicit null: %v", err)
	}
	// Neither an empty string nor a missing key is read as null.
	for name, body := range map[string]string{"empty-date": `{"ordered_on": ""}`, "no-date": `{}`} {
		input := filepath.Join(root, name+".json")
		writeDBRealizationFixture(t, input, body)
		if err := runDBCallCommand(root, "master_data", "find_by_optional_day", "postgres", input, filepath.Join(root, name+"-call.json")); err == nil {
			t.Fatalf("%s was accepted for an optional input", body)
		}
	}

	// A non-date spelling is refused by the typed conversion before connecting
	// with a wrong value.
	err = runDBCallCommand(root, "master_data", "find_by_day", "postgres", badInput, filepath.Join(root, "bad-call.json"))
	if err == nil || !strings.Contains(err.Error(), "std.date") {
		t.Fatalf("a non-date spelling was accepted as a date: %v", err)
	}
}
