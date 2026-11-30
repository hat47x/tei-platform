package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5 lists "型ごとの値を決める出荷実装の拡充" as work still
// to do. The one-record form `tei.number.within` shipped, but its row form did
// not: a rule over a column could ask "every row is non-negative" (#6169) and
// "every row is non-zero" (#6174), but not "every row is within its range".
//
// This test drives the row form through the product path against real
// PostgreSQL rows. The expected answers are written from the rows, not read back
// from the CLI. The range is stated as two constants, which the evaluator writes
// into every row, so each row is compared against the same bounds:
//
//	order 1070: lines 1, 2, 3   quantities 2, 0, 5    -> satisfied
//	order 1071: lines 1, 2      quantities 2, 12      -> not-satisfied
//
// A quantity on either bound is inside the range, so 0 and 10 are not
// counterexamples; 12 is.
const withinDatabase = "tei_destination_order_e2e"

const withinDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_qty_within:\n" +
	"  takes value: number of each row\n" +
	"  takes low: number\n" +
	"  takes high: number\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_qty_within_range:\n" +
	"  sales.order_line.quantity is sales.every_qty_within low: 0 high: 10 per sales.order.lines\n" +
	"```\n"

// withinExamples states the operator's meaning next to it, so `tei validate`
// checks the selected implementation before any row is read.
func withinExamples() string {
	return "# 数量が範囲内の例\n\n" +
		"<!-- tei: cases of sales.every_qty_within expecting satisfied over no rows -->\n" +
		"| value | low | high |\n| --- | --- | --- |\n\n" +
		"<!-- tei: cases of sales.every_qty_within expecting satisfied -->\n" +
		"| value | low | high |\n| --- | --- | --- |\n" +
		"| 2 | 0 | 10 |\n| 0 | 0 | 10 |\n| 10 | 0 | 10 |\n\n" +
		"<!-- tei: cases of sales.every_qty_within expecting not-satisfied -->\n" +
		"| value | low | high |\n| --- | --- | --- |\n" +
		"| 2 | 0 | 10 |\n| 12 | 0 | 10 |\n"
}

func withinWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "languages:") {
		t.Fatal("the reference Workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n  - operator: sales.every_qty_within\n    use: tei.number.every-within\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-every-within.tei.md"),
		[]byte(withinDocument+"\n"+withinExamples()), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err = os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(content), anchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", anchor)
	}
	edited := strings.Replace(string(content), anchor,
		anchor+"    uses validation sales.order.lines.every_qty_within_range\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// openWithinDatabase opens the disposable database the workflow creates and
// refuses to touch any other one.
func openWithinDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != withinDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actual, err)
	}
	return db
}

func TestAnEveryWithinRowRuleIsAnsweredFromPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != withinDatabase {
		t.Fatal("refusing to modify database without explicit disposable database confirmation")
	}
	db := openWithinDatabase(t, dsn)
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric(12,3) not null,
		unit_price numeric(12,2),
		shipped_on varchar
	)`); err != nil {
		t.Fatalf("cannot create the quantity table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 1070, 1, 'A-100', 2, 2),
		(2, 1070, 2, 'B-200', 0, 2),
		(3, 1070, 3, 'C-300', 5, 2),
		(4, 1071, 1, 'A-100', 2, 2),
		(5, 1071, 2, 'B-200', 12, 2)`); err != nil {
		t.Fatalf("cannot insert the quantity rows: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := withinWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the every-within rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order.lines.every_qty_within_range"
	for _, tc := range []struct {
		order  string
		lines  int
		answer string
		why    string
	}{
		{order: "1070", lines: 3, answer: "satisfied", why: "quantities 2, 0 and 5 are all within 0..10"},
		{order: "1071", lines: 2, answer: "not-satisfied", why: "line 2 holds 12, which is above the high bound"},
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
			if len(read.Rows) != tc.lines {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.lines)
			}
			answer, present := read.PerRelation[ruleID]
			if !present {
				t.Fatalf("the every-within rule is absent from perRelation: %+v", read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("order=%s perRelation=%q, independently expected %q (%s)",
					tc.order, answer, tc.answer, tc.why)
			}
			if len(read.PerRelationUndecided) != 0 {
				t.Fatalf("undecided answers where every row was read: %v", read.PerRelationUndecided)
			}
		})
	}
}
