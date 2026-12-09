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

// This test reads a browse (list) Pattern of the second business application
// (examples/stock-ledger) from a real, disposable PostgreSQL database through
// the product CLI.
//
// The expected rows and their order are hand-written from
// testdata/stock-ledger/seed.sql and the Query's `ORDER BY moved_on,
// movement_id`. They are not copied from the CLI output.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestStockListReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_stock_list_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the stock list real PostgreSQL read was not run")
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

	workspace := filepath.Join("..", "..", "examples", "stock-ledger")
	fixtures := filepath.Join("..", "..", "testdata", "stock-ledger")
	binary := buildCLIForLifecycle(t)

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "stock_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	tables := []string{"public.stock_reservations", "public.stock_counts", "public.stock_movements", "public.stock_items", "public.stock_warehouses"}
	for _, table := range tables {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range tables {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	seed, err := os.ReadFile(filepath.Join(fixtures, "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatalf("cannot seed the stock ledger: %v", err)
	}

	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace); validated.code != 0 {
		t.Fatalf("the stock ledger Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The Seed puts movements 101,102,103,104 in warehouse 1. The Query orders
	// by moved_on, movement_id, so 103 (2026-12-01) comes last.
	wantKeys := []string{"101", "102", "104", "103"}
	// The rules are decided from the Seed rows, not from the CLI:
	//   101 quantity 30 -> positive; moved_on 11-01 <= counted_on 11-30
	//   102 quantity  0 -> NOT positive (positive excludes zero); date ok
	//   104 quantity 15 -> positive; moved_on 11-30 == counted_on 11-30
	//   103 quantity 12 -> positive; moved_on 12-01 > counted_on 11-30 -> NOT satisfied
	wantQuantityPositive := map[string]string{
		"101": "satisfied", "102": "not-satisfied", "104": "satisfied", "103": "satisfied",
	}
	wantDateOrder := map[string]string{
		"101": "satisfied", "102": "satisfied", "104": "satisfied", "103": "not-satisfied",
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.warehouse_movements_list",
		"-environment", "development",
		"-input", "warehouse_id=1",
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
			Rows          []json.RawMessage            `json:"rows"`
			PerRow        map[string]map[string]string `json:"perRow"`
			NotAsked      map[string]string            `json:"notAsked"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("invalid CLI JSON: %v (%s)", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the browse read did not succeed: %s", got.stdout)
	}
	if report.Result.Application != "stock_ledger" || report.Result.Query != "stock_ledger.warehouse_movements" {
		t.Fatalf("application=%q query=%q", report.Result.Application, report.Result.Query)
	}
	if report.Result.Data != "stock.movement" {
		t.Fatalf("data=%q", report.Result.Data)
	}
	if !reflect.DeepEqual(report.Result.KeyAttributes, []string{"stock.movement.movement_id"}) {
		t.Fatalf("keyAttributes=%v", report.Result.KeyAttributes)
	}

	// A browse read never claims the relation's every row.
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial", report.Result.Coverage)
	}

	var keys []string
	for _, raw := range report.Result.Rows {
		var row struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatalf("row identity: %v", err)
		}
		keys = append(keys, row.Key)
	}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Fatalf("movement keys=%v, expected independently %v (ORDER BY moved_on, movement_id)", keys, wantKeys)
	}

	for key, want := range wantQuantityPositive {
		if answer := report.Result.PerRow[key]["stock.movement.quantity_positive"]; answer != want {
			t.Fatalf("movement %s quantity_positive=%q, expected independently %q", key, answer, want)
		}
	}
	for key, want := range wantDateOrder {
		if answer := report.Result.PerRow[key]["stock.movement.moved_on_not_after_counted_on"]; answer != want {
			t.Fatalf("movement %s moved_on_not_after_counted_on=%q, expected independently %q", key, answer, want)
		}
	}

	// The Application also uses a rule about stock items. Those attributes are
	// not items of these rows, so the rule is reported not asked rather than
	// answered about the wrong Data.
	for _, rule := range []string{
		"stock.stock_item.on_hand_non_negative",
		"stock.warehouse.stock.sku_unique",
	} {
		reason, present := report.Result.NotAsked[rule]
		if !present {
			t.Fatalf("rule %s is neither asked nor reported not asked", rule)
		}
		if !strings.Contains(reason, "not an item of") {
			t.Fatalf("rule %s: the not-asked reason does not say why: %q", rule, reason)
		}
		for key := range report.Result.PerRow {
			if _, answered := report.Result.PerRow[key][rule]; answered {
				t.Fatalf("rule %s was answered for movement %s although it is about another Data", rule, key)
			}
		}
	}

	// A warehouse with no movements yields an empty list, not a failure and not
	// a claim that the relation is empty.
	t.Run("a warehouse with no rows", func(t *testing.T) {
		if _, err := db.Exec("insert into public.stock_warehouses (warehouse_id, warehouse_code, warehouse_name) values (3, 'WH-EMPTY', 'empty warehouse')"); err != nil {
			t.Fatal(err)
		}
		empty := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "stock_ledger",
			"-pattern", "stock_ledger.warehouse_movements_list",
			"-environment", "development",
			"-input", "warehouse_id=3",
			"-format", "json",
		)
		if empty.code != 0 {
			t.Fatalf("an empty warehouse failed: code=%d stdout=%s", empty.code, empty.stdout)
		}
		var emptyReport struct {
			OK     bool `json:"ok"`
			Result struct {
				Coverage string            `json:"coverage"`
				Rows     []json.RawMessage `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(empty.stdout), &emptyReport); err != nil || !emptyReport.OK {
			t.Fatalf("invalid JSON: %v (%s)", err, empty.stdout)
		}
		if len(emptyReport.Result.Rows) != 0 {
			t.Fatalf("rows=%d, want 0", len(emptyReport.Result.Rows))
		}
		if emptyReport.Result.Coverage != "partial" {
			t.Fatalf("an empty page must still say partial, got %q", emptyReport.Result.Coverage)
		}
	})
}
