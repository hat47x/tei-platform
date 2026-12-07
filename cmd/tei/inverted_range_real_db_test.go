//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `tei.number.some-outside` refuses a wrong range specification: a low above
// its high is reported as an evaluation error, never answered as a witness.
// The synthetic tests fix that behaviour against a fabricated column; this test
// drives the same wrong specification through the product path, over rows a
// real PostgreSQL database returned.
//
// The seed is the number-duals pair:
//
//	order 1090: amounts 10, 0, 20
//	order 1091: amounts 10, 20
//
// The rule states the inverted range `low: 15 high: 5`. Whatever rows the read
// returns, the answer must be the evaluation error that names the wrong range —
// the number of rows must not change it, because the specification is wrong
// before any row is read. The expectations below are written from the
// implementation's contract, not read back from the run.
const outsideInvertedDatabase = "tei_destination_order_e2e"

const outsideInvertedDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.some_amount_inverted_range:\n" +
	"  takes value: number of each row\n" +
	"  takes low: number\n" +
	"  takes high: number\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_amount_inverted:\n" +
	"  sales.order_line.unit_price is sales.some_amount_inverted_range low: 15 high: 5 per sales.order.lines\n" +
	"```\n"

func outsideInvertedFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL inverted range read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != outsideInvertedDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", outsideInvertedDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != outsideInvertedDatabase {
		t.Fatalf("expected %q, got %q: %v", outsideInvertedDatabase, actual, err)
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
	// The seeded values are the source of the row counts the expectations
	// depend on, so a change to them fails here rather than as a wrong
	// expectation.
	var order1090Rows, order1091Rows int
	if err := db.QueryRow(`select
			count(*) filter (where order_id = 1090),
			count(*) filter (where order_id = 1091)
		from public.order_lines`).Scan(&order1090Rows, &order1091Rows); err != nil {
		t.Fatal(err)
	}
	if order1090Rows != 3 || order1091Rows != 2 {
		t.Fatalf("the seeded rows state orders 1090/1091=%d/%d, not 3/2", order1090Rows, order1091Rows)
	}
	return buildCLIForLifecycle(t), dsn
}

func outsideInvertedWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// `sales.order_line.unitPrice` and its `unit_price` column are already
	// declared by the reference Workspace. Only the Query has to return the
	// column.
	installOrderLineResultColumns(t, root,
		[2]string{"unit_price", "sales.order_line.unit_price"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_amount_inverted_range\n    use: tei.number.some-outside\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-inverted-range.tei.md"),
		[]byte(outsideInvertedDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation sales.order.lines.some_amount_inverted\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A wrong range specification is an evaluation error through the product path,
// for every order the seed holds: the number of rows must not change it.
func TestAnInvertedRangeIsAnEvaluationErrorFromPostgres(t *testing.T) {
	binary, dsn := outsideInvertedFixture(t)
	root := outsideInvertedWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the inverted range did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	for _, order := range []string{"1090", "1091"} {
		t.Run("order "+order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, order)
			if got.code == 0 && report.OK && report.Error == nil {
				t.Fatalf("order=%s: the inverted range answered %+v; a wrong specification must be an error, not an answer",
					order, report.Result)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			// The error names the wrong range, so the author can find the
			// declaration that states it.
			if report.Error == nil || !strings.Contains(report.Error.Message, "range specification is wrong") {
				t.Fatalf("order=%s: the error does not name the wrong range: %+v", order, report.Error)
			}
		})
	}
}
