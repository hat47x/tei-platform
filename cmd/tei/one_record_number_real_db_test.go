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
//	non-negative (value.Sign() >= 0): every quantity is >= 0, so both orders
//	  are satisfied on every row.
//	non-zero (value.Sign() != 0): the quantity 0 of order 1001 row 2 refutes
//	  that order; order 1002 has no zero, so it is satisfied.
//	at-most (value <= limit, limit assigned from unit_price): order 1001 row 3
//	  has quantity 5 above its price 0 and refutes that order; order 1002 has
//	  every quantity at or below its own price.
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
		unit_price numeric(12,2) not null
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

	for _, tc := range []struct {
		name    string
		order   string
		answers map[string]string
	}{
		{
			// Order 1001 quantities 2, 0, 5: nothing negative, the 0 refutes
			// non-zero, and 5 above its price 0 refutes at-most.
			name:  "order 1001",
			order: "1001",
			answers: map[string]string{
				"sales.order_line.quantity_not_negative":  "satisfied",
				"sales.order_line.quantity_not_zero":      "not-satisfied",
				"sales.order_line.quantity_at_most_price": "not-satisfied",
			},
		},
		{
			// Order 1002 quantities 3 and 12, both negative-free and non-zero,
			// and each at or below its own price.
			name:  "order 1002",
			order: "1002",
			answers: map[string]string{
				"sales.order_line.quantity_not_negative":  "satisfied",
				"sales.order_line.quantity_not_zero":      "satisfied",
				"sales.order_line.quantity_at_most_price": "satisfied",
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
			if len(report.Result.PerRow) == 0 {
				t.Fatalf("no rows were answered: %s", got.stdout)
			}
			// The row-scoped rules decide a relation; the one-record rules decide
			// each row of it. Both answers must be present for every row.
			for key, rows := range report.Result.PerRow {
				for ruleID, want := range tc.answers {
					if gotAnswer := rows[ruleID]; gotAnswer != want {
						t.Fatalf("order %s row %s rule %s=%q, independently expected %q",
							tc.order, key, ruleID, gotAnswer, want)
					}
				}
			}
		})
	}
}
