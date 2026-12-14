package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestCallableRealizationReadsThroughTheProductViewPath is the product-path
// acceptance of the database-function form: the reference Workspace is copied
// to a temporary root, its detail Query realization is replaced by an existing
// database function, the explicit executor binding selects that form, and
// `tei view -environment` reads the seeded rows through the product CLI.
//
// The expected row values come from testdata/destination-order-change's seed,
// not from the CLI output. Completeness is not claimed: the Workspace no longer
// has the native SQL realization whose relation storage the coverage
// qualification reads, so the read is expected to stay partial while the row
// values and rule answers are still compared.
func TestCallableRealizationReadsThroughTheProductViewPath(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the callable product-path read was not run")
	}
	parsedDSN, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("cannot parse the PostgreSQL DSN: %v", err)
	}
	databaseName := strings.TrimPrefix(parsedDSN.Path, "/")
	if databaseName == "" || os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify database without explicit disposable confirmation: DSN database %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	createOrderLinesTable(t, db, orderLinesTableSpec{})
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed order lines: %v", err)
	}

	// The reusable database asset: one existing function that returns the same
	// detail rows the native SQL realization returned.
	const function = `create or replace function public.find_order_lines(p_order_id bigint)
returns table (order_line_id bigint, line_number bigint, item_code varchar,
               quantity numeric(12,3), unit_price numeric(12,2), shipped_on date)
language sql stable as $$
  select ol.order_line_id, ol.line_number, ol.item_code, ol.quantity, ol.unit_price, ol.shipped_on
  from public.order_lines ol
  where ol.order_id = p_order_id
  order by ol.line_number, ol.order_line_id
$$`
	if _, err := db.Exec(function); err != nil {
		t.Fatalf("cannot create the reusable function: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop function if exists public.find_order_lines(bigint)"); err != nil {
			t.Errorf("cannot clean up the reusable function: %v", err)
		}
	})

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// Replace the native SQL realization for find_by_order with the existing
	// function, and make the explicit binding select that form.
	if err := os.Remove(filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")); err != nil {
		t.Fatalf("cannot remove the SQL realization: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")); err != nil {
		t.Fatalf("cannot remove the SQL source: %v", err)
	}
	callableRealization := `contract-query-database-function-realization {
    database sales_core
    contract sales_core.order_line
    query find_by_order
    function postgres "public.find_order_lines"
    input order_id -> p_order_id
    result {
        column order_line_id -> sales.order_line.order_line_id
        column line_number -> sales.order_line.line_number
        column item_code -> sales.order_line.item_code
        column quantity -> sales.order_line.quantity
        column unit_price -> sales.order_line.unit_price
        column shipped_on -> sales.order_line.shipped_on
    }
}
`
	if err := os.WriteFile(filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order-function.tei"), []byte(callableRealization), 0o644); err != nil {
		t.Fatalf("cannot write the callable realization: %v", err)
	}
	// An additional procedure declaration for this Query must not displace the
	// explicit database-function binding. The procedure is deliberately not
	// installed: this read path must never attempt to execute it.
	procedureRealization := strings.Replace(callableRealization, "contract-query-database-function-realization", "contract-query-stored-procedure-realization", 1)
	procedureRealization = strings.Replace(procedureRealization, "function postgres \"public.find_order_lines\"", "procedure postgres \"public.read_order_lines\"", 1)
	if err := os.WriteFile(filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order-procedure.tei"), []byte(procedureRealization), 0o644); err != nil {
		t.Fatalf("cannot write the procedure declaration: %v", err)
	}
	bindingPath := filepath.Join(root, "environments", "development", "contract-query-executors", "order-line-find-by-order.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	// The form field belongs inside the binding block, before its closing brace.
	closing := strings.LastIndex(string(binding), "}")
	if closing < 0 {
		t.Fatalf("the binding has no closing brace: %s", binding)
	}
	withForm := string(binding[:closing]) + "    form database-function\n" + string(binding[closing:])
	if err := os.WriteFile(bindingPath, []byte(withForm), 0o644); err != nil {
		t.Fatalf("cannot select the database-function form: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the callable Workspace did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001",
		"-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("CLI failed on the callable path: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Query    string `json:"query"`
			Coverage string `json:"coverage"`
			Rows     []struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			} `json:"rows"`
			PerLine  map[string]map[string]string `json:"perRow"`
			PerOrder map[string]string            `json:"perRelation"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the callable read did not succeed: %s", got.stdout)
	}
	// The seed has three lines for order 1001 and the function returns them in
	// line order; the coverage is not claimed complete because completeness is
	// tied to the native SQL relation storage the Workspace no longer declares.
	if report.Result.Coverage == "complete" {
		t.Fatalf("the callable read claimed complete coverage it cannot establish: %s", got.stdout)
	}
	if len(report.Result.Rows) != 3 {
		t.Fatalf("callable read returned %d rows, want 3 (seed order 1001): %s", len(report.Result.Rows), got.stdout)
	}
	wantKeys := []string{"1", "2", "3"}
	for i, want := range wantKeys {
		if report.Result.Rows[i].Key != want {
			t.Fatalf("row %d key = %s, want %s: %s", i, report.Result.Rows[i].Key, want, got.stdout)
		}
	}

	// Expected rule answers and values are read from the independent fixture,
	// not from the callable path's own output.
	rawExpected, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "expected-before.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		Orders map[string]struct {
			PerLine  map[string]map[string]string `json:"perLine"`
			PerOrder map[string]string            `json:"perOrder"`
		} `json:"orders"`
	}
	if err := json.Unmarshal(rawExpected, &expected); err != nil {
		t.Fatal(err)
	}
	want := expected.Orders["1001"]
	for key, wantFields := range want.PerLine {
		gotFields, exists := report.Result.PerLine[key]
		if !exists {
			t.Fatalf("callable read has no rule answer for line %s: %s", key, got.stdout)
		}
		if len(gotFields) != len(wantFields) {
			t.Fatalf("line %s rule answers changed: got=%v want=%v", key, gotFields, wantFields)
		}
		for rule, wantState := range wantFields {
			if gotFields[rule] != wantState {
				t.Fatalf("line %s rule %s = %q, want %q: %s", key, rule, gotFields[rule], wantState, got.stdout)
			}
		}
	}
	for relation, wantState := range want.PerOrder {
		if gotState := report.Result.PerOrder[relation]; gotState != wantState {
			t.Fatalf("order rule %s = %q, want %q: %s", relation, gotState, wantState, got.stdout)
		}
	}
}
