package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5's next product change: a calendar-day column is used
// as a Contract Query input through `tei view -environment`, and the answer comes
// from rows PostgreSQL actually returned.
//
// The input conversion (#6379) and the Browse std.date runtime contract (#6387)
// are tested separately. This test joins them: the Workspace declares a date
// input, the environment entry validates and binds it, and the SQL query filters
// the detail rows by that date.
//
// The seeded rows of order 1001 and the answers written from them:
//
//	key 1: shipped_on 2026-03-31
//	key 2: shipped_on 2026-04-01
//	key 3: shipped_on 2026-05-01
//
// The Query returns rows whose shipped_on is on or after the input day:
//
//	2026-04-01 -> keys 2 and 3
//	2026-05-01 -> key 3
const environmentDateDatabase = "tei_destination_order_e2e"

// environmentDateWorkspace copies the reference Workspace and adds a calendar
// day to the header, maps it as a physical date, and makes the detail Query take
// it as an input. The SQL realization filters on that input, so a conversion that
// drops or coerces it changes the rows the read returns.
func environmentDateWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// 1. The header owns the input attribute.
	orderPath := filepath.Join(root, "semantic", "sales", "order.tei")
	order, err := os.ReadFile(orderPath)
	if err != nil {
		t.Fatal(err)
	}
	order = []byte(replaceOnce(t, string(order),
		"    attribute orderedAt type std.datetime\n",
		"    attribute orderedAt type std.datetime\n    attribute orderedOn type std.date\n"))
	if err := os.WriteFile(orderPath, order, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. The environment entry reads the input's physical storage from this
	// mapping. It must be date, not varchar, for the date conversion to run.
	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	persistence = []byte(replaceOnce(t, string(persistence),
		"    column sales.order.ordered_at -> ordered_at storage datetime-tz required\n",
		"    column sales.order.ordered_at -> ordered_at storage datetime-tz required\n"+
			"    column sales.order.ordered_on -> ordered_on storage date optional\n"))
	if err := os.WriteFile(persistencePath, persistence, 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. The Query declares the input as a calendar day.
	contractPath := filepath.Join(root, "databases", "sales-core", "contracts", "order-line.tei")
	contract, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	// The reference Workspace declares two Queries whose input is the order key
	// (the detail read, and the read filtered by the order's calendar day), so
	// the anchor is the block of the Query this test extends rather than its
	// one input line, which occurs twice now.
	contract = []byte(replaceOnce(t, string(contract),
		"    query find_by_order {\n        input order_id type sales.order_id\n        result sales.order_line many\n    }\n",
		"    query find_by_order {\n        input order_id type sales.order_id\n        input ordered_on type std.date\n        result sales.order_line many\n    }\n"))
	if err := os.WriteFile(contractPath, contract, 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. The SQL realization names the same input and filters on it.
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	realization = []byte(replaceOnce(t, string(realization),
		"    input order_id -> order_id\n",
		"    input order_id -> order_id\n    input ordered_on -> ordered_on\n"))
	if err := os.WriteFile(realizationPath, realization, 0o644); err != nil {
		t.Fatal(err)
	}
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlText = []byte(replaceOnce(t, string(sqlText),
		"WHERE order_id = :order_id\n",
		"WHERE order_id = :order_id\n  AND shipped_on >= :ordered_on\n"))
	if err := os.WriteFile(sqlPath, sqlText, 0o644); err != nil {
		t.Fatal(err)
	}

	// 5. The header-detail binding supplies the input from the header's day.
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	binding = []byte(replaceOnce(t, string(binding),
		"    input sales.order.order_id to order_id\n",
		"    input sales.order.order_id to order_id\n    input sales.order.ordered_on to ordered_on\n"))
	if err := os.WriteFile(bindingPath, binding, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The date input reaches PostgreSQL and filters the rows. Both answers are
// written from the seeded days, not read back from the CLI.
func TestEnvironmentDateInputReadsRealPostgresRows(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL date-input read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != environmentDateDatabase {
		t.Fatal("refusing to modify database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != environmentDateDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on) values
		(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
		(2, 1001, 2, 'B-200', 0, 250, '2026-04-01'),
		(3, 1001, 3, 'C-300', 5, 0, '2026-05-01')`); err != nil {
		t.Fatalf("cannot seed the date-input rows: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := environmentDateWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the date input did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	for _, tc := range []struct {
		day  string
		keys []string
	}{
		{day: "2026-04-01", keys: []string{"2", "3"}},
		{day: "2026-05-01", keys: []string{"3"}},
	} {
		t.Run(tc.day, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id=1001", "-input", "ordered_on="+tc.day,
				"-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			var report struct {
				OK     bool `json:"ok"`
				Result *struct {
					Coverage string `json:"coverage"`
					Rows     []struct {
						Key string `json:"key"`
					} `json:"rows"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("cannot read the report: %v %s", err, got.stdout)
			}
			if !report.OK || report.Result == nil {
				t.Fatalf("the read did not succeed: %s", got.stdout)
			}
			// The Query filters the relation, so the read is partial even though
			// every row it returned was read. That is the coverage contract, not
			// a failure of the date input.
			if report.Result.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial for a filtered relation", report.Result.Coverage)
			}
			if len(report.Result.Rows) != len(tc.keys) {
				t.Fatalf("rows=%d, want %d for day %s", len(report.Result.Rows), len(tc.keys), tc.day)
			}
			for i, key := range tc.keys {
				if report.Result.Rows[i].Key != key {
					t.Fatalf("row %d key=%q, want %q for day %s", i, report.Result.Rows[i].Key, key, tc.day)
				}
			}
		})
	}
}
