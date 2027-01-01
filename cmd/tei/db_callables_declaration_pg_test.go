package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestDBCallablesChecksDeclarationsAgainstRealPostgres runs the catalog
// declaration check against a real PostgreSQL database and a Workspace that
// declares one present function, one missing function, and one procedure. The
// expected statuses are fixed from that fixture, not from the command output.
func TestDBCallablesChecksDeclarationsAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_DB_CALL_PG_DSN")
	if dsn == "" {
		dsn = os.Getenv("TEI_VIEW_PG_DSN")
	}
	if dsn == "" {
		t.Skip("TEI_DB_CALL_PG_DSN and TEI_VIEW_PG_DSN are unset; the catalog declaration check was not run")
	}
	previousDSN, hadDSN := os.LookupEnv("TEI_DB_CALL_PG_DSN")
	if err := os.Setenv("TEI_DB_CALL_PG_DSN", dsn); err != nil {
		t.Fatalf("cannot set the catalog-check DSN for the test: %v", err)
	}
	t.Cleanup(func() {
		if hadDSN {
			_ = os.Setenv("TEI_DB_CALL_PG_DSN", previousDSN)
			return
		}
		_ = os.Unsetenv("TEI_DB_CALL_PG_DSN")
	})
	parsedDSN, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN")
	}
	databaseName := strings.TrimPrefix(parsedDSN.Path, "/")
	if databaseName == "" || os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create a schema without disposable database confirmation: DSN database %q", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	defer db.Close()

	const schema = "tei_catalog_check_slice"
	for _, statement := range []string{
		"DROP SCHEMA IF EXISTS " + schema + " CASCADE",
		"CREATE SCHEMA " + schema,
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text $$",
		"CREATE FUNCTION " + schema + ".find_customer_by_code(p_customer_id bigint) RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text $$",
		"CREATE PROCEDURE " + schema + ".maintain() LANGUAGE plpgsql AS $$ BEGIN NULL; END $$",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("cannot prepare the catalog-check fixture: %v", err)
		}
	}
	defer func() {
		if _, err := db.Exec("DROP SCHEMA IF EXISTS " + schema + " CASCADE"); err != nil {
			t.Logf("could not drop the catalog-check schema: %v", err)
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
    query find_elsewhere {
        input id type customer.customer_id
        result customer.customer zero-or-one
    }
    query maintain {
        result customer.customer zero-or-one
    }
}
`)
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "present-function.tei"), fmt.Sprintf(`contract-query-database-function-realization {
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
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "missing-function.tei"), fmt.Sprintf(`contract-query-database-function-realization {
    database master_data
    contract master_data.customer
    query find_elsewhere
    function postgres "%s.no_such_function"
    input id -> p_customer_id
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))
	writeDBRealizationFixture(t, filepath.Join(root, "databases", "master-data", "query-realizations", "maintain-procedure.tei"), fmt.Sprintf(`contract-query-stored-procedure-realization {
    database master_data
    contract master_data.customer
    query maintain
    procedure postgres "%s.maintain"
    result {
        column customer_id -> customer.customer.customer_id
        column name -> customer.customer.name
    }
}
`, schema))

	outPath := filepath.Join(root, "callables.json")
	if err := runDBCallablesCommand(schema, root, true, outPath); err != nil {
		t.Fatalf("db-callables -check-declarations failed: %v", err)
	}
	encoded, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("the declaration-check answer was not written: %v", err)
	}
	var surface struct {
		SchemaVersion string `json:"schemaVersion"`
		Assets        []struct {
			Identity               string   `json:"identity"`
			CompositeResultColumns []string `json:"compositeResultColumns"`
		} `json:"assets"`
		DeclarationChecks []struct {
			CatalogObject string   `json:"catalogObject"`
			Form          string   `json:"form"`
			Status        string   `json:"status"`
			Reasons       []string `json:"reasons"`
		} `json:"declarationChecks"`
		AuthorityLimits []string `json:"authorityLimits"`
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatalf("the declaration-check answer is not valid JSON: %v", err)
	}
	if surface.SchemaVersion != DBCallablesSchemaVersion {
		t.Fatalf("the db-callables envelope changed: %q", surface.SchemaVersion)
	}
	if len(surface.DeclarationChecks) != 3 {
		t.Fatalf("declaration checks = %d, want 3: %#v", len(surface.DeclarationChecks), surface.DeclarationChecks)
	}
	statusByObject := map[string]string{}
	for _, check := range surface.DeclarationChecks {
		statusByObject[check.Form+"|"+check.CatalogObject] = check.Status
	}
	expectations := map[string]string{
		"database-function|" + schema + ".find_customer":    "current",
		"database-function|" + schema + ".no_such_function": "object-missing",
		"stored-procedure|" + schema + ".maintain":          "declared-not-executable",
	}
	for key, want := range expectations {
		if got := statusByObject[key]; got != want {
			t.Fatalf("%s status = %q, want %q (checks: %#v)", key, got, want, surface.DeclarationChecks)
		}
	}
	// Change only the actual catalog while retaining the declaration. A named
	// subset is insufficient when the added input is required; a default makes
	// omission legal. The SQL bodies are not invoked by this check.
	if _, err := db.Exec("DROP FUNCTION " + schema + ".find_customer(bigint)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		defaultClause string
		want          string
	}{
		{"", "argument-missing"},
		{" DEFAULT 1", "current"},
	} {
		statement := "CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint, p_required bigint" + tc.defaultClause + ") RETURNS TABLE (customer_id bigint, name text) LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text $$"
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		if err := runDBCallablesCommand(schema, root, true, outPath); err != nil {
			t.Fatal(err)
		}
		encoded, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &surface); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, check := range surface.DeclarationChecks {
			if check.CatalogObject == schema+".find_customer" {
				found = true
				if check.Status != tc.want {
					t.Fatalf("default clause %q: got %#v, want %s", tc.defaultClause, check, tc.want)
				}
				if tc.want == "argument-missing" && !strings.Contains(strings.Join(check.Reasons, " "), "p_required") {
					t.Fatalf("missing required input was not named: %#v", check)
				}
			}
		}
		if !found {
			t.Fatal("changed catalog object disappeared")
		}
		if _, err := db.Exec("DROP FUNCTION " + schema + ".find_customer(bigint, bigint)"); err != nil {
			t.Fatal(err)
		}
	}
	// OUT parameters carry result names even when the result text is SETOF
	// record. The declaration remains fixed while a raw output is renamed.
	inputPath := filepath.Join(root, "input.json")
	writeDBRealizationFixture(t, inputPath, `{"id":42}`)
	for _, tc := range []struct {
		output string
		extra  bool
		want   string
	}{
		{"name", false, "current"},
		{"other_name", false, "result-column-missing"},
		{"name", true, "result-column-unmapped"},
	} {
		extraArgument, extraValue := "", ""
		if tc.extra {
			extraArgument, extraValue = ", OUT audit text", ", 'audit'::text"
		}
		statement := "CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint, OUT customer_id bigint, OUT " + tc.output + " text" + extraArgument + ") RETURNS SETOF record LANGUAGE sql STABLE AS $$ SELECT 42::bigint, 'Ada'::text" + extraValue + " $$"
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
		// Use the unfiltered product path too, which must preserve the
		// original public declaration-check entry point.
		if err := runDBCallablesCommand("", root, true, outPath); err != nil {
			t.Fatal(err)
		}
		encoded, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &surface); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, check := range surface.DeclarationChecks {
			if check.CatalogObject == schema+".find_customer" {
				found = true
				if check.Status != tc.want {
					t.Fatalf("output %q: got %#v, want %s", tc.output, check, tc.want)
				}
			}
		}
		if !found {
			t.Fatal("OUT parameter routine disappeared")
		}
		// Independently execute the existing CLI path with the same declaration
		// and valid SQL bodies. Only the extra physical column changes.
		if tc.output == "name" {
			callOut := filepath.Join(t.TempDir(), "call.json")
			err := runDBCallCommand(root, "master_data", "find_by_id", "postgres", inputPath, callOut)
			if tc.extra {
				if err == nil || !strings.Contains(err.Error(), "did not produce a readable result") {
					t.Fatalf("unmapped OUT column was not rejected at runtime: %v", err)
				}
				if _, err := os.Stat(callOut); !os.IsNotExist(err) {
					t.Fatalf("unmapped result produced an answer or unexpected file error: %v", err)
				}
				for _, check := range surface.DeclarationChecks {
					if check.CatalogObject == schema+".find_customer" && !strings.Contains(strings.Join(check.Reasons, " "), "audit") {
						t.Fatalf("catalog did not name the unmapped column: %#v", check)
					}
				}
			} else {
				if err != nil {
					t.Fatalf("the exact mapped OUT result failed: %v", err)
				}
				encoded, err := os.ReadFile(callOut)
				if err != nil {
					t.Fatal(err)
				}
				var answer struct {
					Rows []map[string]any `json:"rows"`
				}
				if err := json.Unmarshal(encoded, &answer); err != nil || len(answer.Rows) != 1 ||
					len(answer.Rows[0]) != 2 || answer.Rows[0]["customer.customer.customer_id"] != float64(42) ||
					answer.Rows[0]["customer.customer.name"] != "Ada" {
					t.Fatalf("exact OUT answer = %#v, %v", answer, err)
				}
			}
		}
		if _, err := db.Exec("DROP FUNCTION " + schema + ".find_customer(bigint)"); err != nil {
			t.Fatal(err)
		}
	}
	// A named composite result is a physical row shape, even without OUT
	// parameters. Use a body that would fail if the catalog command invoked
	// it. Dropped attributes must not be exposed as result columns.
	for _, statement := range []string{
		"CREATE TYPE " + schema + ".customer_row AS (customer_id bigint, discarded text, name text)",
		"ALTER TYPE " + schema + ".customer_row DROP ATTRIBUTE discarded",
		"CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS SETOF " + schema + ".customer_row LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog check must not execute'; END $$",
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name    string
		columns []string
		want    string
	}{
		{"original", []string{"customer_id", "name"}, "current"},
		{"extra", []string{"customer_id", "name", "audit"}, "result-column-unmapped"},
		{"renamed", []string{"customer_id", "other_name"}, "result-column-missing"},
		{"dynamic-record", nil, "current"},
	} {
		t.Run("composite/"+tc.name, func(t *testing.T) {
			if tc.name == "extra" {
				if _, err := db.Exec("ALTER TYPE " + schema + ".customer_row ADD ATTRIBUTE audit text"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "renamed" {
				if _, err := db.Exec("ALTER TYPE " + schema + ".customer_row DROP ATTRIBUTE audit"); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec("ALTER TYPE " + schema + ".customer_row RENAME ATTRIBUTE name TO other_name"); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "dynamic-record" {
				if _, err := db.Exec("DROP FUNCTION " + schema + ".find_customer(bigint)"); err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec("CREATE FUNCTION " + schema + ".find_customer(p_customer_id bigint) RETURNS SETOF record LANGUAGE plpgsql STABLE AS $$ BEGIN RAISE EXCEPTION 'catalog check must not execute'; END $$"); err != nil {
					t.Fatal(err)
				}
			}
			if err := runDBCallablesCommand(schema, root, true, outPath); err != nil {
				t.Fatal(err)
			}
			encoded, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &surface); err != nil {
				t.Fatal(err)
			}
			foundAsset, foundCheck := false, false
			for _, asset := range surface.Assets {
				if asset.Identity == schema+".find_customer" {
					foundAsset = true
					if !slices.Equal(asset.CompositeResultColumns, tc.columns) || (asset.CompositeResultColumns == nil) != (tc.columns == nil) {
						t.Fatalf("composite columns = %#v, want %#v", asset.CompositeResultColumns, tc.columns)
					}
				}
			}
			for _, check := range surface.DeclarationChecks {
				if check.CatalogObject == schema+".find_customer" {
					foundCheck = true
					if check.Status != tc.want {
						t.Fatalf("composite check = %#v, want %s", check, tc.want)
					}
					if tc.name == "extra" && !strings.Contains(strings.Join(check.Reasons, " "), "audit") {
						t.Fatalf("catalog did not name the unmapped composite column: %#v", check)
					}
					if tc.name == "dynamic-record" && !strings.Contains(strings.Join(check.Reasons, " "), "was not checked") {
						t.Fatalf("dynamic record was presented as checked: %#v", check)
					}
				}
			}
			if !foundAsset || !foundCheck {
				t.Fatal("catalog observation or declaration check disappeared")
			}
		})
	}
	// A filter outside the declarations' schema cannot prove absence, even
	// though the catalog returns no matching rows.
	if err := runDBCallablesCommand(schema+"_outside", root, true, outPath); err != nil {
		t.Fatal(err)
	}
	encoded, err = os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &surface); err != nil {
		t.Fatal(err)
	}
	if len(surface.DeclarationChecks) != 3 {
		t.Fatalf("out-of-scope declarations disappeared: %#v", surface.DeclarationChecks)
	}
	for _, check := range surface.DeclarationChecks {
		if check.Status != "catalog-scope-unverified" {
			t.Fatalf("a filtered catalog claimed absence or presence outside its scope: %#v", check)
		}
	}
	if len(surface.AuthorityLimits) == 0 || !strings.Contains(strings.Join(surface.AuthorityLimits, " "), "declaration-checks-compare-catalog-facts") {
		t.Fatalf("the declaration-check authority limits changed: %#v", surface.AuthorityLimits)
	}
}
