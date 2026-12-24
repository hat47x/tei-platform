package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test reads a browse (list) Pattern from a real, disposable PostgreSQL
// database through the product CLI.
//
// The expected rows and their order are hand-written from the Seed in
// testdata/destination-order-change/. They are not copied from the CLI output:
// the Query's SQL says `ORDER BY ordered_at DESC`, and the three seeded orders
// have distinct ordered_at values, so the order and the values follow from the
// Seed and the authored SQL alone.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestBrowsePatternReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the browse real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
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

	workspace := filepath.Join("..", "..", "reference", "workspace")
	fixtures := filepath.Join("..", "..", "testdata", "destination-order-change")
	binary := buildCLIForLifecycle(t)

	// The DDL comes from the same declarations the read uses.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}

	// The Workspace must validate at the same revision the read uses.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The rows are fixed by the Seed: three orders, newest first as the
	// Query's ORDER BY ordered_at DESC states.
	wantKeys := []string{"1001", "1002", "1003"}
	wantStatus := map[string]string{"1001": "draft", "1002": "draft", "1003": "draft"}
	wantTotal := map[string]string{"1001": "12500.00", "1002": "8300.00", "1003": "6200.00"}

	read := func(t *testing.T) struct {
		OK     bool `json:"ok"`
		Result struct {
			Application   string                       `json:"application"`
			Pattern       string                       `json:"pattern"`
			Environment   string                       `json:"environment"`
			Query         string                       `json:"query"`
			Data          string                       `json:"data"`
			KeyAttributes []string                     `json:"keyAttributes"`
			Coverage      string                       `json:"coverage"`
			CoverageWhy   string                       `json:"coverageWhy"`
			Rows          []json.RawMessage            `json:"rows"`
			PerRow        map[string]map[string]string `json:"perRow"`
			NotAsked      map[string]string            `json:"notAsked"`
		} `json:"result"`
	} {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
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
			Result struct {
				Application   string                       `json:"application"`
				Pattern       string                       `json:"pattern"`
				Environment   string                       `json:"environment"`
				Query         string                       `json:"query"`
				Data          string                       `json:"data"`
				KeyAttributes []string                     `json:"keyAttributes"`
				Coverage      string                       `json:"coverage"`
				CoverageWhy   string                       `json:"coverageWhy"`
				Rows          []json.RawMessage            `json:"rows"`
				PerRow        map[string]map[string]string `json:"perRow"`
				NotAsked      map[string]string            `json:"notAsked"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		return report
	}

	t.Run("the list is the rows the Query selected", func(t *testing.T) {
		report := read(t)
		if !report.OK {
			t.Fatal("the browse read did not succeed")
		}
		if report.Result.Application != "order_entry" || report.Result.Pattern != "order_entry.recent_orders" {
			t.Fatalf("application=%q pattern=%q", report.Result.Application, report.Result.Pattern)
		}
		if report.Result.Environment != "development" {
			t.Fatalf("environment=%q", report.Result.Environment)
		}
		if report.Result.Query != "order_entry.recent_orders" || report.Result.Data != "sales.order" {
			t.Fatalf("query=%q data=%q", report.Result.Query, report.Result.Data)
		}
		if !reflect.DeepEqual(report.Result.KeyAttributes, []string{"sales.order.order_id"}) {
			t.Fatalf("keyAttributes=%v", report.Result.KeyAttributes)
		}
		var keys []string
		for _, raw := range report.Result.Rows {
			var row struct {
				Key    string `json:"key"`
				Fields map[string]struct {
					State string `json:"state"`
					Value any    `json:"value"`
				} `json:"fields"`
			}
			if err := json.Unmarshal(raw, &row); err != nil {
				t.Fatalf("row: %v", err)
			}
			keys = append(keys, row.Key)
			if row.Fields["sales.order.status"].Value != wantStatus[row.Key] {
				t.Fatalf("order %s status=%v, expected independently %q",
					row.Key, row.Fields["sales.order.status"].Value, wantStatus[row.Key])
			}
			if row.Fields["sales.order.total"].Value != wantTotal[row.Key] {
				t.Fatalf("order %s total=%v, expected independently %q",
					row.Key, row.Fields["sales.order.total"].Value, wantTotal[row.Key])
			}
			// A column the Query did not select is reported as not fetched,
			// not as an empty value.
			if state := row.Fields["sales.order.external_id"].State; state != "not-fetched" {
				t.Fatalf("order %s external_id state=%q, want not-fetched (the Query selects no such column)", row.Key, state)
			}
		}
		if !reflect.DeepEqual(keys, wantKeys) {
			t.Fatalf("row order=%v, expected independently %v (ORDER BY ordered_at DESC)", keys, wantKeys)
		}
	})

	// A browse read never claims the relation's every row. The Query has a
	// WHERE and an ORDER BY, and this path does not compare them with any
	// relation storage, so complete would be an unfounded claim.
	t.Run("coverage stays partial and says why", func(t *testing.T) {
		report := read(t)
		if report.Result.Coverage != "partial" {
			t.Fatalf("coverage=%q, want partial", report.Result.Coverage)
		}
		if !strings.Contains(report.Result.CoverageWhy, "does not compare") {
			t.Fatalf("coverageWhy does not name what was not verified: %q", report.Result.CoverageWhy)
		}
	})

	// The Application uses rules about order lines as well as orders. A browse
	// read of orders must not answer the order-line rules: their attributes are
	// not items of these rows, and an answer would attach to the wrong rows.
	t.Run("rules about other Data are reported not asked", func(t *testing.T) {
		report := read(t)
		for _, rule := range []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
			"sales.order.lines.line_number_unique",
		} {
			reason, present := report.Result.NotAsked[rule]
			if !present {
				t.Fatalf("rule %s is neither asked nor reported not asked", rule)
			}
			if !strings.Contains(reason, "not an item of") && !strings.Contains(reason, "not asked") {
				t.Fatalf("rule %s: the not-asked reason does not say why: %q", rule, reason)
			}
			for key := range report.Result.PerRow {
				if _, answered := report.Result.PerRow[key][rule]; answered {
					t.Fatalf("rule %s was answered for row %s although it is about another Data", rule, key)
				}
			}
		}
	})

	// The same read renders to a page that carries the coverage statement.
	t.Run("the page states the coverage", func(t *testing.T) {
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-format", "html",
		)
		if got.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", got.code, got.stderr)
		}
		for _, want := range []string{
			"coverage: partial",
			"order_entry.recent_orders",
			"1001",
			"Not asked",
		} {
			if !strings.Contains(got.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
		if strings.Contains(got.stdout, dsn) {
			t.Fatal("the database connection string appeared in the page")
		}
	})

	// A list can be larger than a person can read. The read keeps the first
	// rows up to the cap and says how many it saw and did not print. The Seed
	// above puts three orders in; this test adds 300 more, so the numbers below
	// follow from arithmetic on the fixtures, not from the output.
	t.Run("a list beyond the cap says how many rows were not printed", func(t *testing.T) {
		for i := 0; i < 300; i++ {
			if _, err := db.Exec(`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount)
				values ($1, 11, $2, 'draft', 100.00)`,
				9000+i, "2026-01-02T00:00:00Z"); err != nil {
				t.Fatalf("cannot add a row beyond the cap: %v", err)
			}
		}
		t.Cleanup(func() {
			if _, err := db.Exec("delete from public.orders where order_id >= 9000"); err != nil {
				t.Errorf("cannot remove the extra rows: %v", err)
			}
		})

		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-format", "json",
		)
		if got.code != 0 {
			t.Fatalf("browse read failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				RowsRead    int `json:"rowsRead"`
				RowsPrinted int `json:"rowsPrinted"`
				RowsOmitted int `json:"rowsOmitted"`
				RowLimit    int `json:"rowLimit"`
				Rows        []struct {
					Key string `json:"key"`
				} `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
		}
		// 3 seeded orders + 300 added = 303 read; the default cap is 200.
		if report.Result.RowsRead != 303 {
			t.Fatalf("rowsRead=%d, the Seed plus the added rows is 303", report.Result.RowsRead)
		}
		if report.Result.RowLimit != 200 {
			t.Fatalf("rowLimit=%d, the documented default is 200", report.Result.RowLimit)
		}
		if report.Result.RowsPrinted != 200 || len(report.Result.Rows) != 200 {
			t.Fatalf("rowsPrinted=%d rows=%d, want 200", report.Result.RowsPrinted, len(report.Result.Rows))
		}
		if report.Result.RowsOmitted != 103 {
			t.Fatalf("rowsOmitted=%d, 303 read minus 200 printed is 103", report.Result.RowsOmitted)
		}
		// The kept rows are the first rows of the Query's own order, not an
		// arbitrary subset: the newest order is 1001 and the oldest 1003.
		if report.Result.Rows[0].Key != "1001" {
			t.Fatalf("the first kept row is %q, want 1001 (the newest order)", report.Result.Rows[0].Key)
		}

		// The page must say the same thing, before the table.
		page := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-format", "html",
		)
		if page.code != 0 {
			t.Fatalf("HTML render failed: code=%d stderr=%s", page.code, page.stderr)
		}
		for _, want := range []string{
			`id="rows-omitted"`,
			"103 of 303 rows are not printed",
			"this page keeps 200 rows (limit 200)",
		} {
			if !strings.Contains(page.stdout, want) {
				t.Fatalf("the page does not contain %q", want)
			}
		}
		if strings.Index(page.stdout, `id="rows-omitted"`) > strings.Index(page.stdout, "<table>") {
			t.Fatal("the omission notice comes after the table")
		}

		// Asking for every row keeps them all and prints no notice.
		all := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "order_entry",
			"-pattern", "order_entry.recent_orders",
			"-environment", "development",
			"-input", "from=2026-01-01T00:00:00Z",
			"-row-limit", "0",
			"-format", "json",
		)
		if all.code != 0 {
			t.Fatalf("browse read with -row-limit 0 failed: code=%d stderr=%s", all.code, all.stderr)
		}
		var unlimited struct {
			Result struct {
				RowsRead    int `json:"rowsRead"`
				RowsPrinted int `json:"rowsPrinted"`
				RowsOmitted int `json:"rowsOmitted"`
				RowLimit    int `json:"rowLimit"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(all.stdout), &unlimited); err != nil {
			t.Fatalf("invalid CLI JSON: %v (%s)", err, all.stdout)
		}
		if unlimited.Result.RowLimit != 0 || unlimited.Result.RowsPrinted != 303 || unlimited.Result.RowsOmitted != 0 {
			t.Fatalf("-row-limit 0 kept %d of %d rows with limit %d and %d omitted",
				unlimited.Result.RowsPrinted, unlimited.Result.RowsRead,
				unlimited.Result.RowLimit, unlimited.Result.RowsOmitted)
		}
	})

	// A status is text: 007 and 7 are two codes, and nothing in the value is
	// read as SQL or trimmed.
	t.Run("a text input selects the rows holding exactly that text", func(t *testing.T) {
		statusWorkspace := filepath.Join(t.TempDir(), "workspace")
		if err := os.CopyFS(statusWorkspace, os.DirFS(workspace)); err != nil {
			t.Fatal(err)
		}
		queries := filepath.Join(statusWorkspace, "applications", "order-entry", "queries")
		for file, change := range map[string][2]string{
			"recent_orders.tei": {"input from std.datetime", "input status std.text"},
			"recent_orders.sql": {"o.ordered_at >= :from", "o.status = :status"},
		} {
			text, err := os.ReadFile(filepath.Join(queries, file))
			if err != nil || strings.Count(string(text), change[0]) != 1 {
				t.Fatalf("%s does not hold %q once: %v", file, change[0], err)
			}
			if err := os.WriteFile(filepath.Join(queries, file), []byte(strings.Replace(string(text), change[0], change[1], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { _, _ = db.Exec("update public.orders set status = 'draft'") })
		if _, err := db.Exec("update public.orders set status = case order_id when 1001 then '007' when 1002 then '7' else '受付 済' end"); err != nil {
			t.Fatal(err)
		}
		for status, want := range map[string]string{"007": "1001", "7": "1002", "受付 済": "1003", " 7": "", "7' OR '1'='1": ""} {
			got := runCLIProcessWithStreams(t, binary, "view", "-workspace", statusWorkspace, "-application", "order_entry",
				"-pattern", "order_entry.recent_orders", "-environment", "development", "-input", "status="+status, "-format", "json")
			var report struct {
				Result struct {
					Rows []struct {
						Key string `json:"key"`
					} `json:"rows"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); got.code != 0 || err != nil {
				t.Fatalf("status %q: code=%d err=%v %s", status, got.code, err, got.stdout)
			}
			var keys []string
			for _, row := range report.Result.Rows {
				keys = append(keys, row.Key)
			}
			if strings.Join(keys, ",") != want {
				t.Errorf("status %q read orders %v, want %q", status, keys, want)
			}
			// A completed text read succeeds, with rows and without.
			text := runCLIProcessWithStreams(t, binary, "view", "-workspace", statusWorkspace, "-application", "order_entry",
				"-pattern", "order_entry.recent_orders", "-environment", "development", "-input", "status="+status)
			if text.code != 0 || !strings.Contains(text.stdout, "rows ") {
				t.Errorf("status %q as text: code=%d %s", status, text.code, text.stdout)
			}
		}
	})

	// Refusals must happen before the database is touched where they can, and
	// must never be reported as an empty successful list.
	t.Run("undeclared and missing inputs are refused", func(t *testing.T) {
		for _, args := range [][]string{
			{"-input", "bogus=1"},
			{"-input", "from=not-a-time"},
			nil, // no input at all
		} {
			got := runCLIProcessWithStreams(t, binary,
				append([]string{
					"view", "-workspace", workspace,
					"-application", "order_entry",
					"-pattern", "order_entry.recent_orders",
					"-environment", "development",
					"-format", "json",
				}, args...)...,
			)
			if got.code == 0 {
				t.Fatalf("args=%v: an invalid input was accepted: %s", args, got.stdout)
			}
			var report struct {
				OK    bool `json:"ok"`
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("args=%v: invalid JSON: %v (%s)", args, err, got.stdout)
			}
			if report.OK || report.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("args=%v: error code=%q, want INVALID_ARGUMENT", args, report.Error.Code)
			}
		}
	})

	// A read-only list and detail slice
	// are read through the existing Query and Reader contracts, without a
	// generated application and without writing anything. The fixture is a
	// provisional shape, not owner acceptance: A is inside the search date,
	// B is the day before it, C is closed rather than open, and D is a
	// separate ordering control added only for the sorted reread.
	//
	// The expectations are hand-written from those facts. The Query owns the
	// date comparison and the order; the display position is not a key, and a
	// row the projection does not read is reported as not-fetched rather than
	// as an empty value. No version attribute exists in the reference Data, so
	// this read does not invent one; that missing typed version is reported as
	// a gap for the later handover instead of being replaced by the position.
	t.Run("a provisional order list keeps the date boundary, order, zero and key", func(t *testing.T) {
		searchWorkspace := t.TempDir()
		copyTreeForDestination(t, workspace, searchWorkspace)
		queryDir := filepath.Join(searchWorkspace, "applications", "order-entry", "queries")
		if err := os.WriteFile(filepath.Join(queryDir, "filtered_orders.tei"), []byte(`query order_entry.filtered_orders {
    input from std.date
    datasource sales
    sql postgres file "filtered_orders.sql"
    result {
        column order_id -> sales.order.order_id
        column customer_id -> sales.order.customer_id
        column ordered_at -> sales.order.ordered_at
        column status -> sales.order.status
        column total_amount -> sales.order.total
    }
}
`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(queryDir, "filtered_orders.sql"), []byte(`SELECT
    o.order_id,
    o.customer_id,
    o.ordered_at,
    o.status,
    o.total_amount
FROM public.orders AS o
WHERE o.ordered_on >= :from
  AND o.status = 'open'
ORDER BY o.ordered_on DESC, o.order_id ASC
`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(searchWorkspace, "applications", "order-entry", "patterns", "filtered-orders.tei"), []byte(`pattern order_entry.filtered_orders browse {
    data sales.order
    query order_entry.filtered_orders
}
`), 0o644); err != nil {
			t.Fatal(err)
		}
		if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", searchWorkspace); validated.code != 0 {
			t.Fatalf("the provisional order Workspace did not validate: %s%s", validated.stdout, validated.stderr)
		}

		if _, err := db.Exec(`delete from public.order_lines; delete from public.orders`); err != nil {
			t.Fatalf("cannot replace the fixture rows: %v", err)
		}
		if _, err := db.Exec(`insert into public.orders
			(order_id, customer_id, ordered_at, status, total_amount, ordered_on) values
			(2001, 11, '2031-03-15T09:00:00Z', 'open', 12500.00, '2031-03-15'),
			(2002, 12, '2031-03-14T23:59:59Z', 'open', 8300.00, '2031-03-14'),
			(2003, 13, '2031-04-20T00:00:00Z', 'closed', 6200.00, '2031-04-20')`); err != nil {
			t.Fatalf("cannot seed the provisional orders: %v", err)
		}
		if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on) values
			(71, 2001, 1, 'A-100', 1, 140, '2031-03-15'),
			(72, 2001, 2, 'B-200', 1, 270, '2031-03-15'),
			(81, 2002, 1, 'B-200', 1, 260, '2031-03-14'),
			(91, 2003, 1, 'C-300', 1, 330, '2031-04-20')`); err != nil {
			t.Fatalf("cannot seed the provisional order lines: %v", err)
		}

		type searchReport struct {
			OK     bool `json:"ok"`
			Result struct {
				KeyAttributes []string `json:"keyAttributes"`
				Coverage      string   `json:"coverage"`
				RowsRead      int      `json:"rowsRead"`
				Rows          []struct {
					Key    string `json:"key"`
					Fields map[string]struct {
						State string `json:"state"`
						Value any    `json:"value"`
					} `json:"fields"`
				} `json:"rows"`
			} `json:"result"`
		}
		search := func(day string) searchReport {
			t.Helper()
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", searchWorkspace,
				"-application", "order_entry",
				"-pattern", "order_entry.filtered_orders",
				"-environment", "development",
				"-input", "from="+day,
				"-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("order search for %s failed: code=%d stdout=%s stderr=%s",
					day, got.code, got.stdout, got.stderr)
			}
			var report searchReport
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("invalid search JSON for %s: %v (%s)", day, err, got.stdout)
			}
			return report
		}

		// The boundary day is inclusive for the Query: A is listed, B is not,
		// and C is excluded because the Query filters open orders itself.
		listed := search("2031-03-15")
		if !listed.OK || len(listed.Result.Rows) != 1 || listed.Result.Rows[0].Key != "2001" {
			t.Fatalf("from 2031-03-15 listed %+v, expected only A keyed 2001", listed)
		}
		if !reflect.DeepEqual(listed.Result.KeyAttributes, []string{"sales.order.order_id"}) {
			t.Fatalf("keyAttributes=%v, want the typed order key", listed.Result.KeyAttributes)
		}
		if listed.Result.Coverage != "partial" {
			t.Fatalf("coverage=%q, want partial for a filtered list", listed.Result.Coverage)
		}
		rowA := listed.Result.Rows[0]
		if state := rowA.Fields["sales.order.external_id"].State; state != "not-fetched" {
			t.Fatalf("A external_id state=%q, want not-fetched (the Query selects no such column)", state)
		}
		if _, invented := rowA.Fields["sales.order.version"]; invented {
			t.Fatal("the projection invented a version attribute the Query and Data do not declare")
		}
		if rowA.Key == "1" {
			t.Fatal("the row key is the display position, not the typed business key")
		}

		// An explicit search after the boundary is a successful empty result,
		// not a missing read: the same Query answered, with zero rows.
		empty := search("2031-03-16")
		if !empty.OK || empty.Result.RowsRead != 0 || len(empty.Result.Rows) != 0 {
			t.Fatalf("from 2031-03-16 must answer zero rows successfully: %+v", empty)
		}
		if empty.Result.Coverage != "partial" {
			t.Fatalf("empty coverage=%q, want partial (a search is not the whole relation)", empty.Result.Coverage)
		}

		// A second row on the same boundary day is ordered after A by the
		// Query's tiebreak (order_id ascending). Rereading keeps A's key and
		// only extends the list; the display position cannot replace the key.
		if _, err := db.Exec(`insert into public.orders
			(order_id, customer_id, ordered_at, status, total_amount, ordered_on) values
			(2004, 14, '2031-03-15T08:00:00Z', 'open', 100.00, '2031-03-15')`); err != nil {
			t.Fatalf("cannot add the same-day control row: %v", err)
		}
		withD := search("2031-03-15")
		if len(withD.Result.Rows) != 2 ||
			withD.Result.Rows[0].Key != "2001" || withD.Result.Rows[1].Key != "2004" {
			t.Fatalf("same-day order keys=%v, want [2001 2004] from ORDER BY ordered_on DESC, order_id ASC",
				func() []string {
					keys := make([]string, 0, len(withD.Result.Rows))
					for _, row := range withD.Result.Rows {
						keys = append(keys, row.Key)
					}
					return keys
				}())
		}

		// Opening A by its typed key reads its own detail only. The two lines
		// are 71 (140) and 72 (270), so the tax-exclusive total is 410.
		detail := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", searchWorkspace,
			"-application", "order_entry",
			"-pattern", "order_entry.order_lines_from_day",
			"-environment", "development",
			"-input", "order_id=2001",
			"-input", "ordered_on=2031-03-15",
			"-format", "json",
		)
		if detail.code != 0 {
			t.Fatalf("detail read failed: code=%d stdout=%s stderr=%s", detail.code, detail.stdout, detail.stderr)
		}
		var detailReport struct {
			OK     bool `json:"ok"`
			Result struct {
				Rows []struct {
					Key    string `json:"key"`
					Fields map[string]struct {
						State string `json:"state"`
						Value any    `json:"value"`
					} `json:"fields"`
				} `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(detail.stdout), &detailReport); err != nil {
			t.Fatalf("invalid detail JSON: %v (%s)", err, detail.stdout)
		}
		if !detailReport.OK || len(detailReport.Result.Rows) != 2 {
			t.Fatalf("A detail read rows=%+v, want lines 71 and 72", detailReport)
		}
		total := 0.0
		for i, wantKey := range []string{"71", "72"} {
			row := detailReport.Result.Rows[i]
			if row.Key != wantKey {
				t.Fatalf("detail row %d key=%q, want %q", i, row.Key, wantKey)
			}
			quantity, _ := row.Fields["sales.order_line.quantity"].Value.(string)
			unitPrice, _ := row.Fields["sales.order_line.unit_price"].Value.(string)
			q, qerr := strconv.ParseFloat(quantity, 64)
			u, uerr := strconv.ParseFloat(unitPrice, 64)
			if qerr != nil || uerr != nil {
				t.Fatalf("detail row %s values quantity=%q unit_price=%q", row.Key, quantity, unitPrice)
			}
			total += q * u
		}
		if total != 410 {
			t.Fatalf("A tax-exclusive total=%v, want 410", total)
		}

		// Opening A read it; it did not change A, its lines, or the other
		// orders. The counts and values come from the seed, not from the CLI.
		var status, totalAmount string
		var orders, lines int64
		if err := db.QueryRow(`select status, total_amount::text from public.orders where order_id = 2001`).
			Scan(&status, &totalAmount); err != nil {
			t.Fatalf("cannot reread A after opening it: %v", err)
		}
		if status != "open" || totalAmount != "12500.00" {
			t.Fatalf("opening A changed it: status=%q total=%q", status, totalAmount)
		}
		if err := db.QueryRow(`select count(*) from public.orders`).Scan(&orders); err != nil {
			t.Fatalf("cannot count orders after reading: %v", err)
		}
		if err := db.QueryRow(`select count(*) from public.order_lines`).Scan(&lines); err != nil {
			t.Fatalf("cannot count order lines after reading: %v", err)
		}
		if orders != 4 || lines != 4 {
			t.Fatalf("opening a row changed the fixture: orders=%d lines=%d, want 4 and 4", orders, lines)
		}

		// A fetch failure is not an empty successful search: removing the table
		// makes the same explicit search fail and leaves no successful result.
		for _, table := range []string{"public.order_lines", "public.orders"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Fatalf("cannot remove %s for the failure control: %v", table, err)
			}
		}
		failed := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", searchWorkspace,
			"-application", "order_entry",
			"-pattern", "order_entry.filtered_orders",
			"-environment", "development",
			"-input", "from=2031-03-15",
			"-format", "json",
		)
		var failure struct {
			OK     bool `json:"ok"`
			Result *struct {
				RowsRead int `json:"rowsRead"`
			} `json:"result"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(failed.stdout), &failure); err != nil {
			t.Fatalf("invalid failure JSON: %v (%s)", err, failed.stdout)
		}
		if failed.code == 0 || failure.OK || failure.Error.Code != "VIEW_EXECUTION_FAILED" {
			t.Fatalf("a missing table must fail as a fetch failure, not succeed with zero rows: code=%d %s",
				failed.code, failed.stdout)
		}
		if failure.Result != nil {
			t.Fatalf("a failed read carried a successful result: %s", failed.stdout)
		}
	})
}
