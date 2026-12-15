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

// A first run whose database never received the seed reaches the view with
// rows 0 and no error. The text output has always said "rows 0"; the JSON did
// not state the count, so a caller that read the JSON saw an empty array and
// had to notice it. The two must state the same number, and a read that
// returned no row must say so instead of leaving the caller to guess whether
// the order has no lines or the database has no rows.
//
// The expectations are written from the seed and from what the guide tells a
// first-time user to run; they are not read back from the command's own output.
func TestTheViewStatesHowManyRowsItRead(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the zero-row view report is not checked against PostgreSQL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// The test drops and creates a table, so it runs only against the database
	// the caller named: the confirmation must be the database this test is
	// actually connected to, not any non-empty string.
	var connected string
	if err := db.QueryRow("select current_database()").Scan(&connected); err != nil {
		t.Fatalf("cannot name the database this test is connected to: %v", err)
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != connected {
		t.Fatalf("refusing to modify database %q without the confirmation %q in TEI_VIEW_PG_CONFIRM_ISOLATED", connected, connected)
	}

	// The table exists with the columns the declared Query reads, and holds no
	// row for the order the caller asks about. This is what a first run looks
	// like when the seed was never applied.
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })

	root := t.TempDir()
	if err := copyTree(filepath.Join("..", "..", "reference", "workspace"), root); err != nil {
		t.Fatalf("cannot copy the reference Workspace: %v", err)
	}

	for _, tc := range []struct {
		name string
		rows []struct {
			id, order, line int
		}
		order     string
		wantCount int
		wantNote  bool
	}{
		{
			name:      "the database holds no row for the order",
			rows:      nil,
			order:     "1001",
			wantCount: 0,
			wantNote:  true,
		},
		{
			name: "the database holds the order's three rows",
			rows: []struct {
				id, order, line int
			}{{1, 1001, 1}, {2, 1001, 2}, {3, 1001, 3}},
			order:     "1001",
			wantCount: 3,
			wantNote:  false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := db.Exec("delete from public.order_lines"); err != nil {
				t.Fatal(err)
			}
			for _, row := range tc.rows {
				if _, err := db.Exec(`insert into public.order_lines
					(order_line_id, order_id, line_number, item_code, quantity, unit_price)
					values ($1, $2, $3, 'M-100', 1, 10)`, row.id, row.order, row.line); err != nil {
					t.Fatal(err)
				}
			}

			jsonRun := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines",
				"-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json")
			if jsonRun.code != 0 {
				t.Fatalf("view failed: code=%d stdout=%s stderr=%s", jsonRun.code, jsonRun.stdout, jsonRun.stderr)
			}
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					Coverage string            `json:"coverage"`
					RowCount int               `json:"rowCount"`
					Rows     []json.RawMessage `json:"rows"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(jsonRun.stdout), &report); err != nil {
				t.Fatalf("the view did not answer JSON: %v (%s)", err, jsonRun.stdout)
			}
			if !report.OK {
				t.Fatalf("the view reported a failure: %s", jsonRun.stdout)
			}
			if report.Result.RowCount != tc.wantCount {
				t.Fatalf("rowCount=%d, want %d", report.Result.RowCount, tc.wantCount)
			}
			// The count and the array state one number, so a caller that reads
			// either one is told the same thing.
			if len(report.Result.Rows) != tc.wantCount {
				t.Fatalf("rows holds %d entries but rowCount says %d", len(report.Result.Rows), tc.wantCount)
			}

			textRun := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines",
				"-environment", "development",
				"-input", "order_id="+tc.order, "-format", "text")
			if textRun.code != 0 {
				t.Fatalf("view -format text failed: code=%d stdout=%s stderr=%s", textRun.code, textRun.stdout, textRun.stderr)
			}
			if !strings.Contains(textRun.stdout, "rows ") {
				t.Fatalf("the text view does not state a row count:\n%s", textRun.stdout)
			}
			gotNote := strings.Contains(textRun.stdout, "returned no row")
			if gotNote != tc.wantNote {
				t.Fatalf("the zero-row note appears=%t, want %t:\n%s", gotNote, tc.wantNote, textRun.stdout)
			}
		})
	}
}
