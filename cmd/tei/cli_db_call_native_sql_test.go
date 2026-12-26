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

const dbCallNativeSQLContract = `contract master_data.customer v1.0 {
    query find_by_id {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
    query attempt_write {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
}
`

func dbCallNativeSQLRealization(query, file string) string {
	return fmt.Sprintf(`contract-query-sql-realization {
    database master_data
    contract master_data.customer
    query %s
    sql postgres file "%s"
    input id -> id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, query, file)
}

func dbCallNativeSQLWorkspace(t *testing.T, schema string) string {
	t.Helper()
	root := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(root, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "contracts", "customer.tei"), dbCallNativeSQLContract)
	dir := filepath.Join(root, "databases", "master-data", "query-realizations")
	writeDBRealizationFixture(t, filepath.Join(dir, "find-by-id.tei"), dbCallNativeSQLRealization("find_by_id", "find-by-id.sql"))
	writeDBRealizationFixture(t, filepath.Join(dir, "find-by-id.sql"), "SELECT customer_id, name FROM "+schema+".customer WHERE customer_id = :id\n")
	writeDBRealizationFixture(t, filepath.Join(dir, "attempt-write.tei"), dbCallNativeSQLRealization("attempt_write", "attempt-write.sql"))
	writeDBRealizationFixture(t, filepath.Join(dir, "attempt-write.sql"), "INSERT INTO "+schema+".customer (customer_id, name) VALUES (900, 'Writer') RETURNING customer_id, name\n")
	return root
}

// The execution form is chosen by the caller, never inferred from what is
// declared: an unknown form is refused, and each form refuses a Workspace that
// declares only the other one.
func TestDBCallFormIsExplicitAndNeverInferred(t *testing.T) {
	root := dbCallNativeSQLWorkspace(t, "s")
	cases := []struct {
		name string
		form string
		want string
	}{
		{"unknown form", "stored-procedure", "database-function and native-sql forms only"},
		{"default form needs a function realization", "", "no database-function realization is declared"},
		{"native-sql form with only SQL declared passes the declaration check", "native-sql", "TEI_DB_CALL_PG_DSN must be set"},
	}
	t.Setenv("TEI_DB_CALL_PG_DSN", "")
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := runDBCallFormCommand(root, "master_data", "find_by_id", "postgres", testCase.form, "", "")
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("want an error naming %q, got %v", testCase.want, err)
			}
		})
	}
	// A Workspace that declares no native-sql realization is refused for the
	// native-sql form rather than falling back to another form.
	functionOnly := t.TempDir()
	writeDBRealizationFixture(t, filepath.Join(functionOnly, "tei.workspace.yaml"), "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n")
	writeDBRealizationFixture(t, filepath.Join(functionOnly, "databases", "master-data", "database.tei"), "database master_data {\n    kind relational\n    ownership external-observed\n}\n")
	writeDBRealizationFixture(t, filepath.Join(functionOnly, "databases", "master-data", "contracts", "customer.tei"), dbCallNativeSQLContract)
	err := runDBCallFormCommand(functionOnly, "master_data", "find_by_id", "postgres", "native-sql", "", "")
	if err == nil || !strings.Contains(err.Error(), "no native-sql realization is declared") {
		t.Fatalf("native-sql form without a native-sql realization: %v", err)
	}
}

// TestDBCallNativeSQLResolvesOneRowByKeyOnRealPostgreSQL is the real
// PostgreSQL acceptance of the native-sql form: the declared SQL resolves one
// row by its key (not by name or position), an unresolved key returns no row,
// and a SQL that writes is refused by the server-enforced read-only transaction.
func TestDBCallNativeSQLResolvesOneRowByKeyOnRealPostgreSQL(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the db-call native-sql real PostgreSQL read was not run")
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	if databaseName := strings.TrimPrefix(parsed.Path, "/"); os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") == "" || os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()
	const schema = "tei_db_call_native_sql"
	ctx := context.Background()
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE TABLE " + schema + ".customer (customer_id bigint PRIMARY KEY, name text NOT NULL)",
		// Two customers share a name: a lookup by name or first row would be wrong.
		"INSERT INTO " + schema + ".customer (customer_id, name) VALUES (42, 'Ada'), (43, 'Ada')",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("cannot prepare the db-call fixture: %v", err)
		}
	}
	defer func() { _, _ = db.ExecContext(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE") }()
	t.Setenv("TEI_DB_CALL_PG_DSN", dsn)

	root := dbCallNativeSQLWorkspace(t, schema)
	call := func(query string, id int) ([]map[string]any, error) {
		input := filepath.Join(root, "input.json")
		writeDBRealizationFixture(t, input, fmt.Sprintf(`{"id": %d}`, id))
		out := filepath.Join(root, "call.json")
		if err := runDBCallFormCommand(root, "master_data", query, "postgres", "native-sql", input, out); err != nil {
			return nil, err
		}
		encoded, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		var surface struct {
			Form     string           `json:"form"`
			Callable any              `json:"callable"`
			Rows     []map[string]any `json:"rows"`
		}
		if err := json.Unmarshal(encoded, &surface); err != nil {
			t.Fatalf("the db-call answer is not valid JSON: %v", err)
		}
		if surface.Form != "native-sql" || surface.Callable != nil {
			t.Fatalf("the answer must name the native-sql form and carry no callable: %#v", surface)
		}
		return surface.Rows, nil
	}
	for id, want := range map[int]string{42: "42", 43: "43"} {
		rows, err := call("find_by_id", id)
		if err != nil || len(rows) != 1 || fmt.Sprint(rows[0]["customer.customer.customer_id"]) != want {
			t.Fatalf("key %d must resolve exactly its own row: rows=%v err=%v", id, rows, err)
		}
	}
	if rows, err := call("find_by_id", 99); err != nil || len(rows) != 0 {
		t.Fatalf("an unresolved key must return no row, not another customer: rows=%v err=%v", rows, err)
	}
	// The same INSERT is valid in a read-write transaction (rolled back), so
	// its refusal below can only come from the read-only transaction.
	rw, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rw.ExecContext(ctx, "INSERT INTO "+schema+".customer (customer_id, name) VALUES (900, 'Writer')"); err != nil {
		t.Fatalf("the write fixture is not a valid INSERT: %v", err)
	}
	_ = rw.Rollback()
	if _, err := call("attempt_write", 42); err == nil {
		t.Fatalf("a writing SQL was accepted through the read-only command")
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+schema+".customer").Scan(&count); err != nil || count != 2 {
		t.Fatalf("the read-only transaction still wrote rows: count=%d err=%v", count, err)
	}
}
