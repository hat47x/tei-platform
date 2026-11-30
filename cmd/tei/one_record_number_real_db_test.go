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

// Three one-record implementations ship for a number input, and only
// `tei.number.within` was ever decided on real PostgreSQL rows:
// `tei.number.non-negative`, `tei.number.non-zero` and `tei.number.at-most`
// were covered by synthetic tests alone. The row forms of the last family are
// decided on real rows (every_within_real_db_test.go and friends), so the one
// record form lagged behind its own row form. This test closes that gap.
//
// The expectations are written by hand from the seed and the implementations'
// meaning, not read back from the run:
//
//	order 1001: quantity 2, 0, 5   and unit_price 100, 250, 0
//	order 1002: quantity 3, 12     and unit_price 100, 250
//
//	non-negative (value.Sign() >= 0): every quantity is >= 0, so every row of
//	  both orders is satisfied.
//	non-zero (value.Sign() != 0): only order 1001 row 2 holds 0, so only that
//	  row is not satisfied.
//	at-most (value <= limit, limit assigned from unit_price): only order 1001
//	  row 3 has quantity 5 above its price 0, so only that row is not satisfied.
func TestThreeOneRecordNumberImplementationsDecideRealPostgresRows(t *testing.T) {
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
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2) not null,
		shipped_on varchar
	)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// The table here is not nullable, so the seed's comment about order 1003
	// carrying no lines stays true: the seed only inserts five rows.
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	content = append(content, []byte(
		"languages:\n  - tei.authoring/v1\n"+
			"implementations:\n"+
			"  - operator: sales.not_negative\n    use: tei.number.non-negative\n"+
			"  - operator: sales.not_zero\n    use: tei.number.non-zero\n"+
			"  - operator: sales.at_most_price\n    use: tei.number.at-most\n")...)
	if err := os.WriteFile(manifest, content, 0o644); err != nil {
		t.Fatal(err)
	}
	ruleDoc := "```tei\nnamespace sales\n\n" +
		"operator sales.not_negative:\n  takes value: number\n\n" +
		"operator sales.not_zero:\n  takes value: number\n\n" +
		"operator sales.at_most_price:\n  takes value: number\n  takes limit: number\n\n" +
		"rule sales.order_line.quantity_not_negative:\n" +
		"  sales.order_line.quantity is sales.not_negative\n\n" +
		"rule sales.order_line.quantity_not_zero:\n" +
		"  sales.order_line.quantity is sales.not_zero\n\n" +
		"rule sales.order_line.quantity_at_most_price:\n" +
		"  sales.order_line.quantity is sales.at_most_price limit: sales.order_line.unit_price\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-three-number-rules.tei.md"), []byte(ruleDoc), 0o644); err != nil {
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
			"    uses validation sales.order_line.quantity_not_negative\n"+
			"    uses validation sales.order_line.quantity_not_zero\n"+
			"    uses validation sales.order_line.quantity_at_most_price\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	// The keys are the rows' order_line_id, the same keys the closure reports
	// for every row a read returned. Each one-record rule answers for the row
	// it read, so the expectation is written per row, from the seed:
	//
	//	order 1001: id 1 quantity 2 unit_price 100; id 2 quantity 0 unit_price 250;
	//	            id 3 quantity 5 unit_price 0.
	//	order 1002: id 4 quantity 3 unit_price 100; id 5 quantity 12 unit_price 250.
	for _, tc := range []struct {
		name    string
		order   string
		answers map[string]map[string]string
	}{
		{
			name:  "order 1001",
			order: "1001",
			answers: map[string]map[string]string{
				// 2 >= 0, 0 >= 0, 5 >= 0: nothing is negative.
				"1": {"sales.order_line.quantity_not_negative": "satisfied",
					"sales.order_line.quantity_not_zero":      "satisfied",
					"sales.order_line.quantity_at_most_price": "satisfied"},
				// 0 is not non-zero; 0 is at most 250.
				"2": {"sales.order_line.quantity_not_negative": "satisfied",
					"sales.order_line.quantity_not_zero":      "not-satisfied",
					"sales.order_line.quantity_at_most_price": "satisfied"},
				// 5 is non-zero but above its price 0.
				"3": {"sales.order_line.quantity_not_negative": "satisfied",
					"sales.order_line.quantity_not_zero":      "satisfied",
					"sales.order_line.quantity_at_most_price": "not-satisfied"},
			},
		},
		{
			name:  "order 1002",
			order: "1002",
			answers: map[string]map[string]string{
				// 3 >= 0 and 3 != 0 and 3 <= 100.
				"4": {"sales.order_line.quantity_not_negative": "satisfied",
					"sales.order_line.quantity_not_zero":      "satisfied",
					"sales.order_line.quantity_at_most_price": "satisfied"},
				// 12 >= 0 and 12 != 0 and 12 <= 250.
				"5": {"sales.order_line.quantity_not_negative": "satisfied",
					"sales.order_line.quantity_not_zero":      "satisfied",
					"sales.order_line.quantity_at_most_price": "satisfied"},
			},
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
					PerRow map[string]map[string]string `json:"perRow"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
				t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
			}
			if len(report.Result.PerRow) != len(tc.answers) {
				t.Fatalf("order %s answered %d rows, want %d: %+v",
					tc.order, len(report.Result.PerRow), len(tc.answers), report.Result.PerRow)
			}
			for key, rules := range tc.answers {
				rows, ok := report.Result.PerRow[key]
				if !ok {
					t.Fatalf("order %s has no row %s: %+v", tc.order, key, report.Result.PerRow)
				}
				for ruleID, want := range rules {
					if gotAnswer := rows[ruleID]; gotAnswer != want {
						t.Fatalf("order %s row %s rule %s=%q, independently expected %q",
							tc.order, key, ruleID, gotAnswer, want)
					}
				}
			}
		})
	}
}
