//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5 names the shipped implementations as work still to
// do. The upper bound had both forms (tei.number.at-most, tei.number.every-at-most)
// decided on real PostgreSQL rows; the lower bound had neither, so a rule that
// states "the value is at least its floor" could only be written as an upper
// bound with the operands swapped.
//
// This test decides both new implementations on real PostgreSQL rows. The
// expectations are written by hand from the seed and the implementations'
// meaning, never read back from the run:
//
//	order 1001: quantity 2, 0, 5   and unit_price 100, 250, 0
//	order 1002: quantity 3, 12     and unit_price 100, 250
//
//	at-least (value >= floor, floor assigned from unit_price):
//	  2 >= 100 no, 0 >= 250 no, 5 >= 0 yes   -> only row 3 of order 1001 holds
//	 3 >= 100 no, 12 >= 250 no              -> no row of order 1002 holds.
//
//	every-at-least (every row's quantity >= its own unit_price):
//	  order 1001 has rows below their own price, so the relation refutes the rule;
//	  order 1002 has none, but neither order has any row that holds.
func TestTheAtLeastImplementationsDecideRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot open the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.qty_at_least_price\n    use: tei.number.at-least\n"+
		"  - operator: sales.every_qty_at_least_price\n    use: tei.number.every-at-least\n")
	ruleDoc := "```tei\nnamespace sales\n\n" +
		"operator sales.qty_at_least_price:\n  takes value: number\n  takes floor: number\n\n" +
		"operator sales.every_qty_at_least_price:\n" +
		"  takes value: number of each row\n  takes floor: number of each row\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order_line.qty_at_least_price:\n" +
		"  sales.order_line.quantity is sales.qty_at_least_price floor: sales.order_line.unit_price\n\n" +
		"rule sales.order.lines.every_qty_at_least_price:\n" +
		"  sales.order_line.quantity is sales.every_qty_at_least_price floor: sales.order_line.unit_price per sales.order.lines\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-at-least-rules.tei.md"), []byte(ruleDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(appContent), anchor,
		anchor+
			"    uses validation sales.order_line.qty_at_least_price\n"+
			"    uses validation sales.order.lines.every_qty_at_least_price\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	const oneRecordRule = "sales.order_line.qty_at_least_price"
	const rowRule = "sales.order.lines.every_qty_at_least_price"

	// The per-row answers of the one-record rule, and the relation's answer of
	// the row rule, for each order. Both are hand-written from the seed.
	for _, tc := range []struct {
		name     string
		order    string
		rows     int
		perRow   map[string]string // order_line_id -> the one-record answer
		relation string            // the row rule's answer for the whole relation
		why      string
	}{
		{
			name:  "order 1001",
			order: "1001",
			rows:  3,
			perRow: map[string]string{
				// 2 >= 100 is false; 0 >= 250 is false; 5 >= 0 is true.
				"1": "not-satisfied",
				"2": "not-satisfied",
				"3": "satisfied",
			},
			// Rows 1 and 2 are below their own price, so the relation refutes
			// the rule even though row 3 holds.
			relation: "not-satisfied",
			why:      "rows 1 and 2 hold less than their own price",
		},
		{
			name:     "order 1002",
			order:    "1002",
			rows:     2,
			perRow:   map[string]string{"4": "not-satisfied", "5": "not-satisfied"},
			relation: "not-satisfied",
			why:      "3 < 100 and 12 < 250",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runCLIProcessWithStreams(t, binary,
				"view", "-workspace", root, "-application", "order_entry",
				"-pattern", "order_entry.order_lines", "-environment", "development",
				"-input", "order_id="+tc.order, "-format", "json",
			)
			if got.code != 0 {
				t.Fatalf("view failed: %s%s", got.stdout, got.stderr)
			}
			var report struct {
				OK     bool `json:"ok"`
				Result struct {
					PerRow          map[string]map[string]string `json:"perRow"`
					PerRelation     map[string]string            `json:"perRelation"`
					PerRowUndecided map[string]json.RawMessage   `json:"perRowUndecided"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
				t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
			}
			if len(report.Result.PerRow) != tc.rows {
				t.Fatalf("order %s answered %d rows, want %d: %+v",
					tc.order, len(report.Result.PerRow), tc.rows, report.Result.PerRow)
			}
			for key, want := range tc.perRow {
				rows, ok := report.Result.PerRow[key]
				if !ok {
					t.Fatalf("order %s has no row %s: %+v", tc.order, key, report.Result.PerRow)
				}
				if answer := rows[oneRecordRule]; answer != want {
					t.Fatalf("order %s row %s %s=%q, independently expected %q (%s)",
						tc.order, key, oneRecordRule, answer, want, tc.why)
				}
			}
			answer, present := report.Result.PerRelation[rowRule]
			if !present {
				t.Fatalf("the every-at-least rule is absent from perRelation: %+v", report.Result.PerRelation)
			}
			if answer != tc.relation {
				t.Fatalf("order %s perRelation[%s]=%q, independently expected %q (%s)",
					tc.order, rowRule, answer, tc.relation, tc.why)
			}
			if len(report.Result.PerRowUndecided) != 0 {
				t.Fatalf("undecided answers where every row was read: %v", report.Result.PerRowUndecided)
			}
		})
	}
}
