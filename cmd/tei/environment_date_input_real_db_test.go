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
// are tested separately. This test joins them against the reference Workspace
// itself: it declares the date input, the environment entry validates and binds
// it, and the SQL query filters the detail rows by that date.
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

// The reference Workspace itself declares the calendar-day Query input:
// `sales.order.orderedOn` (std.date) is stored as a `date` column, and the
// `find_by_order_from_day` Query takes it as `ordered_on`, filtering the lines
// by the day they shipped (decision section 7). The test therefore needs no
// workspace of its own; it reads the reference data through the product entry.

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
	root := filepath.Join("..", "..", "reference", "workspace")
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
				"-pattern", "order_entry.order_lines_from_day", "-environment", "development",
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
