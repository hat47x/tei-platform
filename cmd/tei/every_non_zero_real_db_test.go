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
// to do. The one-record form `tei.number.non-zero` shipped, but its row form did
// not: a rule over a column could ask "every row is non-negative" (#6169) but
// not "every row is non-zero".
//
// This test drives the row form through the product path against real
// PostgreSQL rows. The expected answers are written from the rows, not read back
// from the CLI:
//
//	order 1060: lines 1, 2   amounts 10, 2.5   -> satisfied
//	order 1061: lines 1, 2   amounts 10, 0     -> not-satisfied
//
// Zero is a value, so it is the counterexample; a row that holds no value is a
// different case and stays undecided.
const nonZeroDatabase = "tei_destination_order_e2e"

const nonZeroDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_amount_not_zero:\n" +
	"  takes value: number of each row\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_amount_not_zero:\n" +
	"  sales.order_line.unit_price is sales.every_amount_not_zero per sales.order.lines\n" +
	"```\n"

// nonZeroExamples states the operator's meaning next to it, so `tei validate`
// checks the selected implementation before any row is read.
func nonZeroExamples() string {
	return "# 単価が0でない例\n\n" +
		"<!-- tei: cases of sales.every_amount_not_zero expecting satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.every_amount_not_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 2.5 |\n\n" +
		"<!-- tei: cases of sales.every_amount_not_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n"
}

func nonZeroWorkspace(t *testing.T) string {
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
		"implementations:\n  - operator: sales.every_amount_not_zero\n    use: tei.number.every-non-zero\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-every-non-zero.tei.md"),
		[]byte(nonZeroDocument+"\n"+nonZeroExamples()), 0o644); err != nil {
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
		anchor+"    uses validation sales.order.lines.every_amount_not_zero\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// openNonZeroDatabase opens the disposable database the workflow creates and
// refuses to touch any other one.
func openNonZeroDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != nonZeroDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actual, err)
	}
	return db
}

func TestAnEveryNonZeroRowRuleIsAnsweredFromPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != nonZeroDatabase {
		t.Fatal("refusing to modify database without explicit disposable database confirmation")
	}
	db := openNonZeroDatabase(t, dsn)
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
		t.Fatalf("cannot create the amount table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 1060, 1, 'A-100', 2, 10),
		(2, 1060, 2, 'B-200', 1, 2.5),
		(3, 1061, 1, 'A-100', 2, 10),
		(4, 1061, 2, 'B-200', 1, 0)`); err != nil {
		t.Fatalf("cannot insert the amount rows: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := nonZeroWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the every-non-zero rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order.lines.every_amount_not_zero"
	for _, tc := range []struct {
		order  string
		lines  int
		answer string
		why    string
	}{
		{order: "1060", lines: 2, answer: "satisfied", why: "amounts 10 and 2.5 are both not zero"},
		{order: "1061", lines: 2, answer: "not-satisfied", why: "line 2 holds 0, which is the counterexample"},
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
				t.Fatalf("the every-non-zero rule is absent from perRelation: %+v", read.PerRelation)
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
