package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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
}
