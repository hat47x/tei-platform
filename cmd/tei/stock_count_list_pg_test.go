package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test reads the stock ledger's stock-count list (a browse Pattern) from
// a real, disposable PostgreSQL database through the product CLI.
//
// Recording a stock count is one thing; reading the counts back through the
// product's declared read path is another. The write was verified by
// tools/reference-stock-movement-slice against the effect-commit boundary;
// this test verifies that the SAME Workspace declares a read for the counts
// and that the product CLI answers it from the same tables the write filled.
//
// The expected rows and their order are hand-written from
// testdata/stock-ledger/seed.sql (counts 201 and 202 in warehouse 1) and the
// Query's `ORDER BY counted_on, stock_count_id`. They are not copied from the
// CLI output. The per-row rule answers follow the same independence: the
// Application's rules about movements and stock items are not about these
// rows, so the read must report them as not asked, with a reason.
//
// A missing DSN skips the test. A skip is not a pass: the workflow that runs
// this file rejects a skip that names the DSN.
func TestStockCountListReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_stock_list_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the stock count list real PostgreSQL read was not run")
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

	// The Seed puts counts 201 (SKU-A, 135) and 202 (SKU-B, 0) in warehouse 1,
	// both counted on 2026-11-30. The Query orders by counted_on,
	// stock_count_id, so 201 comes before 202 on the same day. The row's
	// values arrive under their attribute names, with a state per field; the
	// tests read the present ones and compare them with the Seed.
	wantKeys := []string{"201", "202", "204"}
	// counted_on is a calendar day, and the reader of a calendar day takes
	// YYYY-MM-DD text (decision section 7): a moment's day depends on a zone
	// the record does not hold, so the day is what the read answers. The
	// comment above already states the meaning as "counted on 2026-11-30".
	wantRows := map[string]map[string]string{
		"201": {"stock.stock_count.sku": "SKU-A",
			"stock.stock_count.counted_quantity": "135",
			"stock.stock_count.counted_on":       "2026-11-30"},
		"202": {"stock.stock_count.sku": "SKU-B",
			"stock.stock_count.counted_quantity": "0",
			"stock.stock_count.counted_on":       "2026-11-30"},
		"204": {"stock.stock_count.sku": "SKU-A",
			"stock.stock_count.counted_quantity": "-3",
			"stock.stock_count.counted_on":       "2026-11-30"},
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", workspace,
		"-application", "stock_ledger",
		"-pattern", "stock_ledger.stock_counts_list",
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
	if report.Result.Application != "stock_ledger" || report.Result.Query != "stock_ledger.stock_counts" {
		t.Fatalf("application=%q query=%q", report.Result.Application, report.Result.Query)
	}
	if report.Result.Data != "stock.stock_count" {
		t.Fatalf("data=%q", report.Result.Data)
	}
	if !reflect.DeepEqual(report.Result.KeyAttributes, []string{"stock.stock_count.stock_count_id"}) {
		t.Fatalf("keyAttributes=%v", report.Result.KeyAttributes)
	}

	// A browse read never claims the relation's every row, even though this
	// warehouse's counts happen to be all the counts the Seed holds.
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial", report.Result.Coverage)
	}

	var keys []string
	values := map[string]map[string]string{}
	for _, raw := range report.Result.Rows {
		// A row carries its key and its fields; each field names the
		// attribute and holds a state (present, not-fetched, ...) with its
		// value when present.
		var row struct {
			Key    string `json:"key"`
			Fields map[string]struct {
				State string `json:"state"`
				Value any    `json:"value"`
			} `json:"fields"`
		}
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatalf("row shape: %v", err)
		}
		keys = append(keys, row.Key)
		values[row.Key] = map[string]string{}
		for attribute, field := range row.Fields {
			if field.State != "present" {
				continue
			}
			switch v := field.Value.(type) {
			case string:
				values[row.Key][attribute] = v
			case float64:
				values[row.Key][attribute] = strings.TrimSuffix(strconv.FormatFloat(v, 'f', -1, 64), ".0")
			default:
				values[row.Key][attribute] = fmt.Sprint(v)
			}
		}
	}
	if !reflect.DeepEqual(keys, wantKeys) {
		t.Fatalf("count keys=%v, expected independently %v (ORDER BY counted_on, stock_count_id)", keys, wantKeys)
	}
	for key, want := range wantRows {
		for column, wantValue := range want {
			if gotValue := values[key][column]; gotValue != wantValue {
				t.Fatalf("count %s %s=%q, expected independently %q", key, column, gotValue, wantValue)
			}
		}
	}

	// The counted quantity's own rule is answered per row, from the Seed
	// values alone: 135 and 0 satisfy it (0 is the empty shelf, a fact), and
	// the negative -3 does not. The answer comes from the read, not from the
	// write path that refused the same negative value.
	wantRule := map[string]string{
		"201": "satisfied", "202": "satisfied", "204": "not-satisfied",
	}
	for key, want := range wantRule {
		if answer := report.Result.PerRow[key]["stock.stock_count.counted_quantity_non_negative"]; answer != want {
			t.Fatalf("count %s counted_quantity_non_negative=%q, expected independently %q", key, answer, want)
		}
	}

	// The Application's rules about movements and stock items are still not
	// about these rows. The read must report them as not asked rather than
	// answer them about the wrong Data.
	for _, rule := range []string{
		"stock.movement.quantity_positive",
		"stock.movement.moved_on_not_after_counted_on",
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
				t.Fatalf("rule %s was answered for count %s although it is about another Data", rule, key)
			}
		}
	}

	// A warehouse with no counts yields an empty list, not a failure and not a
	// claim that the relation is empty.
	t.Run("a warehouse with no counts", func(t *testing.T) {
		if _, err := db.Exec("insert into public.stock_warehouses (warehouse_id, warehouse_code, warehouse_name) values (3, 'WH-EMPTY', 'empty warehouse')"); err != nil {
			t.Fatal(err)
		}
		empty := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "stock_ledger",
			"-pattern", "stock_ledger.stock_counts_list",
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
