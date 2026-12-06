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

// plan/NOW.md road item 5 records, as `動く（試験だけ）`, that a row-set example may
// write three different "no value" states:
//
//	an empty cell      -> the row holds no value   (undecided is a wrong guess: it is a value)
//	the word not-fetched -> the row was not read
//	the answer undecided -> the answer, not a cell value
//
// Those states were pinned only while scanning the markdown
// (internal/syntax/operator_cases_not_fetched_test.go and its neighbours), which
// never asks whether the shipped `validate` accepts the same table or whether the
// selected implementation agrees with it. This test drives the example table and
// the rule through the product path against real PostgreSQL rows.
//
// The expected answers are written from the rows, not read back from the CLI:
//
//	order 1080  lines 1..3  unit_price 4, NULL, 6  -> every_price_at_most 10 is
//	   undecided, because the NULL row refutes nothing but cannot be compared,
//	   and the rule states no `absent as` mapping
//
// The empty cell is the point: it is a value-absent row, not an unread row and
// not the answer word `undecided`. The example tables state that for the shipped
// implementation, and `validate` refuses a table whose stated answer disagrees.
const blankExampleDatabase = "tei_destination_order_e2e"

const blankExampleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.at_most_price:\n" +
	"  takes value: number of each row\n" +
	"  takes limit: number\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_price_at_most_ten:\n" +
	"  sales.order_line.unit_price is sales.at_most_price limit: 10 per sales.order.lines\n" +
	"```\n"

// blankExampleCases states the no-value spellings next to the operator, so
// `tei validate` checks the selected implementation before any row is read.
//
// Every table states the answer the shipped implementation actually gives, which
// is the point of the test: an empty cell and the word `not-fetched` are
// different states, and neither is the answer word `undecided`.
func blankExampleCases() string {
	return "# 単価の例\n\n" +
		// An empty cell is a row that holds no value. With no `absent as` mapping
		// stated by the declaration, every-at-most cannot compare it, so the
		// example is undecided. It is written with the column present and
		// nothing between the pipes.
		"<!-- tei: cases of sales.at_most_price expecting undecided -->\n" +
		"| value | limit |\n| --- | --- |\n" +
		"| 4 | 10 |\n|  | 10 |\n| 6 | 10 |\n\n" +
		// The word not-fetched is a row that was not read. It is written as the
		// word, never as an empty cell: the two spellings mean different states.
		"<!-- tei: cases of sales.at_most_price expecting undecided -->\n" +
		"| value | limit |\n| --- | --- |\n" +
		"| 4 | 10 |\n| not-fetched | 10 |\n\n" +
		// A row above its limit is the counterexample the declaration's
		// `refutes on some rows` speaks about.
		"<!-- tei: cases of sales.at_most_price expecting not-satisfied -->\n" +
		"| value | limit |\n| --- | --- |\n" +
		"| 4 | 10 |\n| 12 | 10 |\n\n" +
		// The empty relation is satisfied because no row refutes it.
		"<!-- tei: cases of sales.at_most_price expecting satisfied over no rows -->\n" +
		"| value | limit |\n| --- | --- |\n"
}

func blankExampleWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n  - operator: sales.at_most_price\n    use: tei.number.every-at-most\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-blank-example.tei.md"),
		[]byte(blankExampleDocument+"\n"+blankExampleCases()), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(content), anchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", anchor)
	}
	edited := strings.Replace(string(content), anchor,
		anchor+"    uses validation sales.order.lines.every_price_at_most_ten\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func openBlankExampleDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != blankExampleDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actual, err)
	}
	return db
}

func TestRowSetExampleNoValueSpellingsAreAnsweredFromPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != blankExampleDatabase {
		t.Fatal("refusing to modify database without explicit disposable database confirmation")
	}
	db := openBlankExampleDatabase(t, dsn)
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{UnitPriceNullable: true})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	// Order 1080 has a line whose unit_price is NULL: the row that makes the
	// blank cell in the example mean something on real data.
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 1080, 1, 'A-100', 1, 4),
		(2, 1080, 2, 'B-200', 1, NULL),
		(3, 1080, 3, 'C-300', 1, 6)`); err != nil {
		t.Fatalf("cannot insert the price rows: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := blankExampleWorkspace(t)
	// validate checks the operator's examples against the implementation the
	// Workspace selects, so a blank cell read as 0, or as not-fetched, would
	// disagree with the stated meaning before any row is read.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the blank-cell example did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order.lines.every_price_at_most_ten"
	report, got := runRowScopedProductView(t, binary, root, "1080")
	if got.code != 0 || !report.OK || report.Error != nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	// A row holding no value is not a price above ten, so it does not refute the
	// rule; but the rule states no `absent as` mapping, so the implementation
	// cannot compare that row either. No row refutes, and one row cannot be
	// compared, so the relation is undecided rather than satisfied. This is the
	// distinction the example table states, on real rows.
	if answer := report.Result.PerRelation[ruleID]; answer != "undecided" {
		t.Fatalf("relation answer=%q, want undecided (lines 4, NULL, 6 against a limit of 10): %+v",
			answer, report.Result)
	}
	// The undecided answer is explained, not silent, and the explanation must be
	// the right one: the row's unit_price is SQL NULL, so the reason is
	// `value-null`. A reader that reported `value-not-fetched` (the row was not
	// read) would be a different, wrong statement about the same rows, so the
	// reason is asserted rather than only counted.
	reason, held := report.Result.PerRelationUndecided[ruleID]
	if !held {
		t.Fatalf("undecided reasons=%v, want one naming %s", report.Result.PerRelationUndecided, ruleID)
	}
	if !strings.HasPrefix(reason, "value-null") {
		t.Fatalf("undecided reason=%q, want value-null (the row holds no value, it was read): %+v",
			reason, report.Result)
	}
	// The rows are still readable: a blank cell is not an unread row.
	if len(report.Result.PerRow) != 3 {
		t.Fatalf("row count=%d, want 3: %+v", len(report.Result.PerRow), report.Result.PerRow)
	}
}
