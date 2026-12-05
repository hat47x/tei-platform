package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The four remaining existential duals of the `number` universals (decision
// section 18). Before them the `number` type could only ask "every row is ...",
// so the matching "some row is ..." rules had no implementation to select.
//
//	every-non-zero    ∀x. x != 0     -> some-zero    ∃x. x = 0
//	every-at-least    ∀x. x >= floor -> some-below   ∃x. x < floor
//	every-at-most     ∀x. x <= limit -> some-above   ∃x. x > limit
//	every-within      ∀x. low<=x<=high -> some-outside ∃x. x<low or x>high
//
// The dual is not "some-non-X": the inequality turns over. `every-at-least`
// states x >= floor, so its dual is x < floor, not x >= floor.
//
// The rows this test inserts, and the answer each rule must give:
//
//	order 1090: amounts 10, 0, 20   -> some-zero satisfied, some-below satisfied,
//	                                   some-above satisfied, some-outside satisfied
//	order 1091: amounts 10, 20      -> some-zero not-satisfied, some-below not-satisfied,
//	                                   some-above satisfied, some-outside satisfied
//
// The bounds are stated by the rules themselves: floor 5, limit 15,
// low 5 / high 15. So on both orders the amount 20 is above the limit and
// outside the range, while only 1090 holds a zero and a value below the floor.
//
// The expectations are read from those rows, not from the CLI.

const numberDualDatabase = "tei_destination_order_e2e"

const numberDualDocument = "# 金額の量化\n\n" +
	"```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.some_amount_zero:\n" +
	"  takes value: number of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_amount_below_floor:\n" +
	"  takes value: number of each row\n" +
	"  takes floor: number\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_amount_above_limit:\n" +
	"  takes value: number of each row\n" +
	"  takes limit: number\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_amount_outside_range:\n" +
	"  takes value: number of each row\n" +
	"  takes low: number\n" +
	"  takes high: number\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_amount_zero:\n" +
	"  sales.order_line.unit_price is sales.some_amount_zero per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_amount_below_floor:\n" +
	"  sales.order_line.unit_price is sales.some_amount_below_floor floor: 5 per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_amount_above_limit:\n" +
	"  sales.order_line.unit_price is sales.some_amount_above_limit limit: 15 per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_amount_outside_range:\n" +
	"  sales.order_line.unit_price is sales.some_amount_outside_range low: 5 high: 15 per sales.order.lines\n" +
	"```\n"

// numberDualExamples states the empty relation and the row shapes this test
// asks about, so `tei validate` checks all four implementations against the
// meaning the declaration states before any row is read.
func numberDualExamples() string {
	return "# 金額の例\n\n" +
		"<!-- tei: cases of sales.some_amount_zero expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_amount_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n\n" +
		"<!-- tei: cases of sales.some_amount_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 20 |\n\n" +
		"<!-- tei: cases of sales.some_amount_below_floor expecting satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 10 | 5 |\n| 0 | 5 |\n\n" +
		"<!-- tei: cases of sales.some_amount_below_floor expecting not-satisfied -->\n" +
		"| value | floor |\n| --- | --- |\n" +
		"| 10 | 5 |\n| 20 | 5 |\n\n" +
		"<!-- tei: cases of sales.some_amount_above_limit expecting satisfied -->\n" +
		"| value | limit |\n| --- | --- |\n" +
		"| 10 | 15 |\n| 20 | 15 |\n\n" +
		"<!-- tei: cases of sales.some_amount_above_limit expecting not-satisfied -->\n" +
		"| value | limit |\n| --- | --- |\n" +
		"| 10 | 15 |\n| 15 | 15 |\n\n" +
		"<!-- tei: cases of sales.some_amount_outside_range expecting satisfied -->\n" +
		"| value | low | high |\n| --- | --- | --- |\n" +
		"| 10 | 5 | 15 |\n| 20 | 5 | 15 |\n\n" +
		"<!-- tei: cases of sales.some_amount_outside_range expecting not-satisfied -->\n" +
		"| value | low | high |\n| --- | --- | --- |\n" +
		"| 5 | 5 | 15 |\n| 15 | 5 | 15 |\n"
}

// numberDualFixture seeds the amounts and returns the CLI binary the product
// path uses.
func numberDualFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL number dual read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != numberDualDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", numberDualDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != numberDualDatabase {
		t.Fatalf("expected %q, got %q: %v", numberDualDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
		values
			(1, 1090, 1, 'A-100', 1, 10),
			(2, 1090, 2, 'B-200', 1, 0),
			(3, 1090, 3, 'C-300', 1, 20),
			(4, 1091, 1, 'A-100', 1, 10),
			(5, 1091, 2, 'B-200', 1, 20)
	`); err != nil {
		t.Fatalf("cannot seed the amount rows: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to
	// them shows up as a wrong expectation rather than as a silently
	// different read.
	var zeros, belowFive, aboveFifteen, order1090, order1091 int
	if err := db.QueryRow(`select
			count(*) filter (where unit_price = 0),
			count(*) filter (where unit_price < 5),
			count(*) filter (where unit_price > 15),
			count(*) filter (where order_id = 1090),
			count(*) filter (where order_id = 1091)
		from public.order_lines`).Scan(&zeros, &belowFive, &aboveFifteen, &order1090, &order1091); err != nil {
		t.Fatal(err)
	}
	if zeros != 1 || belowFive != 1 || aboveFifteen != 2 || order1090 != 3 || order1091 != 2 {
		t.Fatalf("the seeded rows state zeros=%d below5=%d above15=%d orders 1090/1091=%d/%d, not 1/1/2/3/2",
			zeros, belowFive, aboveFifteen, order1090, order1091)
	}
	return buildCLIForLifecycle(t), dsn
}

// numberDualWorkspace copies the reference Workspace and writes the four
// operators, their rules and the selections over the amount attribute.
func numberDualWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// `sales.order_line.unitPrice` and its `unit_price` column are already
	// declared by the reference Workspace. Only the Query has to return the
	// column: without it the reader reports the attribute as not read, which
	// is a different state from "no value".
	installOrderLineResultColumns(t, root,
		[2]string{"unit_price", "sales.order_line.unit_price"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_amount_zero\n    use: tei.number.some-zero\n"+
		"  - operator: sales.some_amount_below_floor\n    use: tei.number.some-below\n"+
		"  - operator: sales.some_amount_above_limit\n    use: tei.number.some-above\n"+
		"  - operator: sales.some_amount_outside_range\n    use: tei.number.some-outside\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-number-duals.tei.md"),
		[]byte(numberDualDocument+"\n"+numberDualExamples()), 0o644); err != nil {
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
			"    uses validation sales.order.lines.some_amount_zero\n"+
			"    uses validation sales.order.lines.some_amount_below_floor\n"+
			"    uses validation sales.order.lines.some_amount_above_limit\n"+
			"    uses validation sales.order.lines.some_amount_outside_range\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the operators' own examples and then answers all four
// existential questions for the rows PostgreSQL returned.
func TestNumberExistentialDualsDecideRealPostgresRows(t *testing.T) {
	binary, dsn := numberDualFixture(t)
	root := numberDualWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the number dual rules: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		someZero    = "sales.order.lines.some_amount_zero"
		someBelow   = "sales.order.lines.some_amount_below_floor"
		someAbove   = "sales.order.lines.some_amount_above_limit"
		someOutside = "sales.order.lines.some_amount_outside_range"
	)
	for _, tc := range []struct {
		order   string
		rows    int
		zero    string
		below   string
		above   string
		outside string
		why     string
	}{
		{order: "1090", rows: 3, zero: "satisfied", below: "satisfied",
			above: "satisfied", outside: "satisfied",
			why: "amounts 10, 0 and 20 hold a zero, a value below the floor 5 and one above the limit 15"},
		{order: "1091", rows: 2, zero: "not-satisfied", below: "not-satisfied",
			above: "satisfied", outside: "satisfied",
			why: "amounts 10 and 20 hold no zero and nothing below the floor 5, but 20 is above the limit 15"},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil || read.Coverage != "complete" {
				t.Fatalf("the read did not cover the relation: %+v", read)
			}
			if len(read.Rows) != tc.rows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.rows)
			}
			for _, want := range []struct {
				rule, answer string
			}{
				{someZero, tc.zero}, {someBelow, tc.below},
				{someAbove, tc.above}, {someOutside, tc.outside},
			} {
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("%s is absent from perRelation: %+v", want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
						tc.order, want.rule, answer, read.PerRelationUndecided, want.answer, tc.why)
				}
			}
		})
	}
}
