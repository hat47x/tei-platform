package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test reads a second, independent business application (a stock ledger)
// through the product CLI against a real, disposable PostgreSQL database.
//
// The expected answers are hand-written from the Seed rows in
// testdata/stock-ledger/expected.json. They are not copied from the CLI output:
// every value is derivable from the rule's meaning and the Seed alone.
//
// A missing DSN skips the test; the skip is not a pass. The disposable-database
// name is confirmed before any DDL runs, the same way the destination-order
// suite does it.
func TestStockLedgerReadsRealPostgresThroughTheProductCLI(t *testing.T) {
	const databaseName = "tei_stock_ledger_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the stock ledger real PostgreSQL read was not run")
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

	// The DDL comes from the same declarations the read uses. A hand-written
	// table would let the schema and the Workspace drift apart without the
	// test noticing.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspace,
		"-database", "stock_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	if !strings.Contains(ddl.stdout, `"stock_items"`) {
		t.Fatalf("the generated DDL does not create stock_items: %s", ddl.stdout)
	}
	// sku_unique holds within one warehouse. The warehouse column is kept by
	// Relation Storage, and the constraint names it together with the SKU.
	if !strings.Contains(ddl.stdout, `UNIQUE ("warehouse_id", "sku")`) {
		t.Fatalf("the generated DDL does not scope the SKU constraint to the warehouse: %s", ddl.stdout)
	}

	for _, table := range []string{"public.stock_reservations", "public.stock_counts", "public.stock_movements", "public.stock_items", "public.stock_warehouses"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.stock_reservations", "public.stock_counts", "public.stock_movements", "public.stock_items", "public.stock_warehouses"} {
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

	rawExpected, err := os.ReadFile(filepath.Join(fixtures, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		Warehouses map[string]struct {
			Keys              []string          `json:"keys"`
			SKUOrder          []string          `json:"skuOrder"`
			OnHand            map[string]string `json:"onHand"`
			OnHandNonNegative map[string]string `json:"onHandNonNegative"`
			SKUUnique         string            `json:"skuUnique"`
		} `json:"warehouses"`
		Movements map[string]struct {
			QuantityPositive         string `json:"quantityPositive"`
			MovedOnNotAfterCountedOn string `json:"movedOnNotAfterCountedOn"`
		} `json:"movements"`
		LowStock struct {
			Below             string            `json:"below"`
			Keys              []string          `json:"keys"`
			OnHandNonNegative map[string]string `json:"onHandNonNegative"`
			NotAsked          []string          `json:"notAsked"`
		} `json:"lowStock"`
	}
	if err := json.Unmarshal(rawExpected, &expected); err != nil {
		t.Fatalf("cannot read the independent expectation: %v", err)
	}
	if len(expected.LowStock.Keys) == 0 || len(expected.LowStock.NotAsked) == 0 {
		t.Fatal("the independent expectation has no low-stock list")
	}
	if len(expected.Warehouses) != 2 || len(expected.Movements) != 5 {
		t.Fatalf("the independent expectation lost rows: warehouses=%d movements=%d",
			len(expected.Warehouses), len(expected.Movements))
	}

	// The Workspace must validate at the same revision the database read uses,
	// and the SKU rule must no longer be reported as declared-but-unenforced.
	validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspace)
	if validated.code != 0 {
		t.Fatalf("the stock ledger Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}
	if strings.Contains(validated.stdout+validated.stderr, "RULE_PHYSICAL_ENFORCEMENT_UNDECLARED") {
		t.Fatalf("sku_unique is still reported as unenforced: %s%s", validated.stdout, validated.stderr)
	}

	// The database itself enforces the rule, and no more than the rule: a second
	// SKU-A in warehouse 1 is refused (unique_violation, 23505), while SKU-B,
	// which only warehouse 1 holds, is accepted in warehouse 2. Both inserts
	// run in a rolled-back transaction so the Seed the reads expect is intact.
	t.Run("the database refuses a duplicate SKU only within one warehouse", func(t *testing.T) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec("savepoint same_warehouse"); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec("insert into public.stock_items (stock_item_id, sku, on_hand, reserved, warehouse_id) values (14, 'SKU-A', 1, 0, 1)")
		if err == nil || !strings.Contains(err.Error(), "23505") {
			t.Fatalf("a second SKU-A in warehouse 1 was not refused as a unique violation: %v", err)
		}
		if _, err := tx.Exec("rollback to savepoint same_warehouse"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec("insert into public.stock_items (stock_item_id, sku, on_hand, reserved, warehouse_id) values (23, 'SKU-B', 1, 0, 2)"); err != nil {
			t.Fatalf("SKU-B in warehouse 2 was refused, so the constraint is stricter than the rule: %v", err)
		}
	})

	t.Run("stock items per warehouse", func(t *testing.T) {
		for _, warehouse := range []string{"1", "2"} {
			want := expected.Warehouses[warehouse]
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "stock_ledger",
				"-pattern", "stock_ledger.warehouse_stock",
				"-environment", "development",
				"-input", "warehouse_id="+warehouse,
				"-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("warehouse=%s: CLI failed: code=%d stdout=%s stderr=%s", warehouse, got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					Relation      string                       `json:"relation"`
					KeyAttributes []string                     `json:"keyAttributes"`
					Coverage      string                       `json:"coverage"`
					Rows          []json.RawMessage            `json:"rows"`
					PerRow        map[string]map[string]string `json:"perRow"`
					PerRelation   map[string]string            `json:"perRelation"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("warehouse=%s: invalid CLI JSON: %v (%s)", warehouse, err, got.stdout)
			}
			if !report.OK || report.Result.Coverage != "complete" {
				t.Fatalf("warehouse=%s: the read was not complete: %s", warehouse, got.stdout)
			}
			if report.Result.Relation != "stock.warehouse.stock" {
				t.Fatalf("warehouse=%s: relation=%q", warehouse, report.Result.Relation)
			}
			if !reflect.DeepEqual(report.Result.KeyAttributes, []string{"stock.stock_item.stock_item_id"}) {
				t.Fatalf("warehouse=%s: keyAttributes=%v", warehouse, report.Result.KeyAttributes)
			}
			if len(report.Result.Rows) != len(want.Keys) {
				t.Fatalf("warehouse=%s: rows=%d, want=%d", warehouse, len(report.Result.Rows), len(want.Keys))
			}
			// The rows arrive in the Query's declared order (ORDER BY sku), and
			// the business key set is the one the Seed put there.
			var rowKeys []string
			for _, raw := range report.Result.Rows {
				var row struct {
					Key string `json:"key"`
				}
				if err := json.Unmarshal(raw, &row); err != nil {
					t.Fatalf("warehouse=%s: row identity: %v", warehouse, err)
				}
				if _, err := strconv.ParseInt(row.Key, 10, 64); err != nil {
					t.Fatalf("warehouse=%s: row key %q is not a stock item identity", warehouse, row.Key)
				}
				rowKeys = append(rowKeys, row.Key)
			}
			if !reflect.DeepEqual(rowKeys, want.Keys) {
				t.Fatalf("warehouse=%s: row order=%v, want %v (ORDER BY sku)", warehouse, rowKeys, want.Keys)
			}
			// The rule answers are the independent expectation, row by row.
			for key, answer := range want.OnHandNonNegative {
				gotAnswer, present := report.Result.PerRow[key]["stock.stock_item.on_hand_non_negative"]
				if !present {
					t.Fatalf("warehouse=%s: no on_hand_non_negative answer for stock item %s", warehouse, key)
				}
				if gotAnswer != answer {
					t.Fatalf("warehouse=%s: stock item %s on_hand_non_negative=%q, expected independently %q",
						warehouse, key, gotAnswer, answer)
				}
			}
			if len(report.Result.PerRow) != len(want.OnHandNonNegative) {
				t.Fatalf("warehouse=%s: perRow has %d rows, the expectation has %d",
					warehouse, len(report.Result.PerRow), len(want.OnHandNonNegative))
			}
			if answer := report.Result.PerRelation["stock.warehouse.stock.sku_unique"]; answer != want.SKUUnique {
				t.Fatalf("warehouse=%s: sku_unique=%q, expected independently %q", warehouse, answer, want.SKUUnique)
			}
		}
	})

	t.Run("movements per warehouse", func(t *testing.T) {
		for _, warehouse := range []string{"1", "2"} {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "stock_ledger",
				"-pattern", "stock_ledger.warehouse_movements",
				"-environment", "development",
				"-input", "warehouse_id="+warehouse,
				"-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("warehouse=%s: CLI failed: code=%d stdout=%s stderr=%s", warehouse, got.code, got.stdout, got.stderr)
			}
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					Relation        string                       `json:"relation"`
					Coverage        string                       `json:"coverage"`
					Rows            []json.RawMessage            `json:"rows"`
					PerRow          map[string]map[string]string `json:"perRow"`
					PerRowUndecided map[string]map[string]string `json:"perRowUndecided"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
				t.Fatalf("warehouse=%s: invalid CLI JSON: %v (%s)", warehouse, err, got.stdout)
			}
			if !report.OK || report.Result.Coverage != "complete" {
				t.Fatalf("warehouse=%s: the read was not complete: %s", warehouse, got.stdout)
			}
			if report.Result.Relation != "stock.warehouse.movements" {
				t.Fatalf("warehouse=%s: relation=%q", warehouse, report.Result.Relation)
			}
			// Which movements belong to the warehouse is decided by the Seed, not
			// by the Query: warehouse 1 holds 101,102,103,104 and warehouse 2
			// holds 105.
			wantKeys := map[string][]string{
				"1": {"101", "102", "104", "103"},
				"2": {"105"},
			}[warehouse]
			var rowKeys []string
			for _, raw := range report.Result.Rows {
				var row struct {
					Key string `json:"key"`
				}
				if err := json.Unmarshal(raw, &row); err != nil {
					t.Fatalf("warehouse=%s: row identity: %v", warehouse, err)
				}
				rowKeys = append(rowKeys, row.Key)
			}
			if !reflect.DeepEqual(rowKeys, wantKeys) {
				t.Fatalf("warehouse=%s: movement keys=%v, want %v (ORDER BY moved_on, movement_id)",
					warehouse, rowKeys, wantKeys)
			}
			for _, key := range wantKeys {
				want, ok := expected.Movements[key]
				if !ok {
					t.Fatalf("the independent expectation has no movement %s", key)
				}
				answers := report.Result.PerRow[key]
				if answers["stock.movement.quantity_positive"] != want.QuantityPositive {
					t.Fatalf("movement %s quantity_positive=%q, expected independently %q",
						key, answers["stock.movement.quantity_positive"], want.QuantityPositive)
				}
				if want.MovedOnNotAfterCountedOn == "undecided" {
					// A movement with no counted_on has no answer either way, and
					// the reason names the attribute that carried no value. Reading
					// "undecided" as satisfied would hide a real unknown.
					if answers["stock.movement.moved_on_not_after_counted_on"] != "undecided" {
						t.Fatalf("movement %s moved_on_not_after_counted_on=%q, expected independently undecided",
							key, answers["stock.movement.moved_on_not_after_counted_on"])
					}
					reason, present := report.Result.PerRowUndecided[key]["stock.movement.moved_on_not_after_counted_on"]
					if !present || !strings.Contains(reason, "stock.movement.counted_on") {
						t.Fatalf("movement %s: the undecided reason does not name counted_on: %v",
							key, report.Result.PerRowUndecided[key])
					}
				} else if answers["stock.movement.moved_on_not_after_counted_on"] != want.MovedOnNotAfterCountedOn {
					t.Fatalf("movement %s moved_on_not_after_counted_on=%q, expected independently %q",
						key, answers["stock.movement.moved_on_not_after_counted_on"], want.MovedOnNotAfterCountedOn)
				}
			}
		}
	})

	// One Application reads both relations of the warehouse, one header-detail
	// Pattern each (#6630). Each read asks only the rules about its own rows and
	// names every other rule of the Application as not asked, with the reason;
	// none of them is answered, and none is silently dropped.
	t.Run("one Application reads both relations and asks each read only its own rules", func(t *testing.T) {
		cases := []struct {
			pattern  string
			asked    []string
			notAsked []string
		}{
			{
				pattern:  "stock_ledger.warehouse_stock",
				asked:    []string{"stock.stock_item.on_hand_non_negative", "stock.warehouse.stock.sku_unique"},
				notAsked: []string{"stock.movement.quantity_positive", "stock.movement.moved_on_not_after_counted_on", "stock.reservation.quantity_positive", "stock.stock_count.counted_quantity_non_negative"},
			},
			{
				pattern:  "stock_ledger.warehouse_movements",
				asked:    []string{"stock.movement.quantity_positive", "stock.movement.moved_on_not_after_counted_on"},
				notAsked: []string{"stock.stock_item.on_hand_non_negative", "stock.warehouse.stock.sku_unique", "stock.reservation.quantity_positive", "stock.stock_count.counted_quantity_non_negative"},
			},
		}
		for _, tc := range cases {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", workspace,
				"-application", "stock_ledger",
				"-pattern", tc.pattern,
				"-environment", "development",
				"-input", "warehouse_id=1",
				"-format", "json",
			)
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					PerRow      map[string]map[string]string `json:"perRow"`
					PerRelation map[string]string            `json:"perRelation"`
					NotAsked    map[string]string            `json:"notAsked"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
				t.Fatalf("%s: code=%d err=%v stdout=%s stderr=%s", tc.pattern, got.code, err, got.stdout, got.stderr)
			}
			answered := map[string]bool{}
			for _, answers := range report.Result.PerRow {
				for rule := range answers {
					answered[rule] = true
				}
			}
			for rule := range report.Result.PerRelation {
				answered[rule] = true
			}
			for _, rule := range tc.asked {
				if !answered[rule] {
					t.Fatalf("%s: rule %s about these rows was not answered: %s", tc.pattern, rule, got.stdout)
				}
				if _, present := report.Result.NotAsked[rule]; present {
					t.Fatalf("%s: rule %s about these rows was reported as not asked", tc.pattern, rule)
				}
			}
			for _, rule := range tc.notAsked {
				if answered[rule] {
					t.Fatalf("%s: rule %s about other rows was answered from these rows", tc.pattern, rule)
				}
				if reason := report.Result.NotAsked[rule]; !strings.Contains(reason, "not asked here") {
					t.Fatalf("%s: rule %s is neither answered nor named as not asked (reason %q)", tc.pattern, rule, reason)
				}
			}
			if len(report.Result.NotAsked) != len(tc.notAsked) {
				t.Fatalf("%s: notAsked=%v, want exactly %v", tc.pattern, report.Result.NotAsked, tc.notAsked)
			}
		}
	})

	// The low-stock list is a browse Pattern of the same Application: every
	// warehouse's stock items whose on-hand is below a threshold, fewest first.
	// It answers the per-row rule for each listed item and names the rest of
	// the Application's rules as not asked: a page of rows cannot decide the
	// SKU uniqueness of a warehouse, and the movement rules are about other
	// rows.
	t.Run("the low-stock list reads every warehouse fewest first", func(t *testing.T) {
		want := expected.LowStock
		got := runCLIProcessWithStreams(t, binary,
			"view", "-workspace", workspace,
			"-application", "stock_ledger",
			"-pattern", "stock_ledger.low_stock",
			"-environment", "development",
			"-input", "below="+want.Below,
			"-format", "json",
		)
		if got.code != 0 {
			t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Query    string                       `json:"query"`
				Data     string                       `json:"data"`
				Coverage string                       `json:"coverage"`
				Rows     []struct{ Key string }       `json:"rows"`
				PerRow   map[string]map[string]string `json:"perRow"`
				NotAsked map[string]string            `json:"notAsked"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
			t.Fatalf("err=%v stdout=%s", err, got.stdout)
		}
		if report.Result.Query != "stock_ledger.low_stock" || report.Result.Data != "stock.stock_item" {
			t.Fatalf("query=%q data=%q", report.Result.Query, report.Result.Data)
		}
		// A list is the rows one Query selected, never a whole relation.
		if report.Result.Coverage != "partial" {
			t.Fatalf("coverage=%q, a browse list must be partial", report.Result.Coverage)
		}
		var keys []string
		for _, row := range report.Result.Rows {
			keys = append(keys, row.Key)
		}
		if !reflect.DeepEqual(keys, want.Keys) {
			t.Fatalf("rows=%v, want %v (on_hand < %s, ORDER BY on_hand, stock_item_id)", keys, want.Keys, want.Below)
		}
		for key, answer := range want.OnHandNonNegative {
			if got := report.Result.PerRow[key]["stock.stock_item.on_hand_non_negative"]; got != answer {
				t.Fatalf("stock item %s on_hand_non_negative=%q, expected independently %q", key, got, answer)
			}
		}
		var notAsked []string
		for rule := range report.Result.NotAsked {
			notAsked = append(notAsked, rule)
		}
		sort.Strings(notAsked)
		if !reflect.DeepEqual(notAsked, want.NotAsked) {
			t.Fatalf("notAsked=%v, want %v", notAsked, want.NotAsked)
		}
	})

	// The same list with its threshold declared as a whole number. The CLI
	// parses -input as int64 and the driver hands that value to PostgreSQL,
	// which compares it with the numeric on_hand column. The rows are the ones
	// the decimal threshold "50" selects, because 50 and 50.0 are the same
	// number.
	t.Run("a whole-number threshold reads the same rows", func(t *testing.T) {
		want := expected.LowStock
		if want.Below != "50" {
			t.Fatalf("this subtest assumes the expected threshold is the whole number 50, got %q", want.Below)
		}
		root := t.TempDir()
		copyTreeForDestination(t, workspace, root)
		file := filepath.Join(root, "applications", "stock-ledger", "queries", "low_stock.tei")
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		const decl = "input below std.decimal"
		if strings.Count(string(raw), decl) != 1 {
			t.Fatalf("%q was not found once in %s", decl, file)
		}
		if err := os.WriteFile(file, []byte(strings.Replace(string(raw), decl, "input below std.integer", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		run := func(below string) cliProcessStreams {
			return runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root,
				"-application", "stock_ledger",
				"-pattern", "stock_ledger.low_stock",
				"-environment", "development",
				"-input", "below="+below,
				"-format", "json",
			)
		}
		got := run("50")
		if got.code != 0 {
			t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
		}
		var report struct {
			OK     bool `json:"ok"`
			Result struct {
				Rows []struct{ Key string } `json:"rows"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
			t.Fatalf("err=%v stdout=%s", err, got.stdout)
		}
		var keys []string
		for _, row := range report.Result.Rows {
			keys = append(keys, row.Key)
		}
		if !reflect.DeepEqual(keys, want.Keys) {
			t.Fatalf("rows=%v, want %v", keys, want.Keys)
		}
		// A fraction is not a whole number: it is refused before any read.
		if refused := run("49.5"); refused.code == 0 || !strings.Contains(refused.stdout+refused.stderr, "must be an integer") {
			t.Fatalf("49.5 was not refused as an integer: code=%d %s%s", refused.code, refused.stdout, refused.stderr)
		}
	})

}
