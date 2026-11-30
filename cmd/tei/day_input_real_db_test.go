//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` names the next product change: a `tei view -environment` read
// that uses a calendar day as a Contract Query input and reads the result from
// real PostgreSQL. #6379 gave the environment entry its date conversion and
// #6387 gave the Browse runtime `std.date` its typed binding, but nothing
// joined them: no test passed a day from the command line to a Query that
// filters on a `date` column.
//
// This test joins them. It copies the reference Workspace, declares one
// calendar day on the header Data the Pattern reads, stores it as a `date`
// column, adds a Contract Query whose input is that day, binds it to a
// header-detail Pattern, and runs the product CLI against the disposable
// database. The expectations are stated from the seed: the day 2026-04-01 is
// the bound, so the rows on it and after it are the ones the Query returns, and
// a day that does not exist is refused before any SQL runs.
func TestACalendarDayIsAContractQueryInputOfARealPostgresRead(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read with a calendar-day Query input not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	// The bound is 2026-04-01. One row is before it, one is on it, one is after
	// it, and all three belong to the order the Query also filters on.
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01'),
			(3, 1001, 3, 'C-300', 5, 0,   '2026-04-02'),
			(4, 1002, 1, 'D-400', 7, 10,  '2026-04-05')
	`); err != nil {
		t.Fatalf("cannot seed the order lines: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := calendarDayInputWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace with a calendar-day Query input did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	// The read filters on the day from the command line. The rows PostgreSQL
	// returned are the ones on and after the bound of order 1001, and the day
	// column is read as the day it holds.
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines_by_ship_day",
		"-environment", "development",
		"-input", "order_id=1001", "-input", "shipped_from=2026-04-01",
		"-format", "json",
	)
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage string `json:"coverage"`
			Rows     []struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			} `json:"rows"`
		} `json:"result"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if got.code != 0 || !report.OK {
		code := ""
		if report.Error != nil {
			code = report.Error.Code + ": " + report.Error.Message
		}
		t.Fatalf("the read with a calendar-day input failed: code=%d %s\n%s", got.code, code, got.stdout)
	}
	// The seed decides the expectation: 2026-03-31 is before the bound and
	// belongs to another order, so exactly the two rows on and after it, of
	// order 1001, are returned.
	if len(report.Result.Rows) != 2 {
		t.Fatalf("the read returned %d rows, want the 2 rows on and after 2026-04-01", len(report.Result.Rows))
	}
	const dayAttribute = "sales.order_line.shipped_on"
	want := map[string]string{"2": "2026-04-01", "3": "2026-04-02"}
	for key, wantDay := range want {
		var rowKey string
		for _, row := range report.Result.Rows {
			if row.Key == key {
				rowKey = key
				field := row.Fields[dayAttribute]
				if field.State != "present" || field.Value != wantDay {
					t.Fatalf("row %s reads %#v, want the day %s", key, field, wantDay)
				}
			}
		}
		if rowKey == "" {
			t.Fatalf("row %s is missing from the read: %+v", key, report.Result.Rows)
		}
	}

	// A day the calendar does not have is refused as the argument it is, before
	// any SQL runs. The refusal names the input and the spelling section 7 fixes.
	bad := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines_by_ship_day",
		"-environment", "development",
		"-input", "order_id=1001", "-input", "shipped_from=2026-02-30",
		"-format", "json",
	)
	if bad.code == 0 {
		t.Fatalf("an impossible calendar day was accepted: %s", bad.stdout)
	}
	for _, want := range []string{"INVALID_ARGUMENT", "shipped_from", "calendar date", "YYYY-MM-DD"} {
		if !strings.Contains(bad.stdout, want) {
			t.Fatalf("the refusal does not name %q: %s", want, bad.stdout)
		}
	}
}
