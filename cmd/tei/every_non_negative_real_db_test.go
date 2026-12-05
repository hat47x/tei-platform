package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` road item 5 lists the shipped implementations whose row form
// was missing: a number row operator could only compare a value against another
// column, so "every row's amount is not negative" had no implementation to
// select. tei.number.every-non-negative is that row form of
// tei.number.non-negative.
//
// This test drives it through the product path: a Workspace, a rule over a
// column, the selection, and `tei validate` answering the examples the operator
// states. The expected answers are written from the rows, not read back from the
// CLI.
//
//	order 1050: lines 1, 2, 3   amounts 10, 0, 2.5   -> satisfied
//	order 1051: lines 1, 2      amounts 10, -0.01    -> not-satisfied
//
// The rows come from a real PostgreSQL read, so the answer is not only the
// example check: `tei view` asks the database and the implementation decides.
const nonNegativeDatabase = "tei_destination_order_e2e"

const nonNegativeDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_amount_at_least_zero:\n" +
	"  takes value: number of each row\n" +
	"  refutes on some rows\n" +
	"\n" +
	"rule sales.order.lines.every_amount_at_least_zero:\n" +
	"  sales.order_line.unit_price is sales.every_amount_at_least_zero per sales.order.lines\n" +
	"\n" +
	"operator sales.some_amount_negative:\n" +
	"  takes value: number of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_amount_negative:\n" +
	"  sales.order_line.unit_price is sales.some_amount_negative per sales.order.lines\n" +
	"```\n"

// nonNegativeExamples states the empty relation and the two orders this test
// asks about, so `tei validate` checks the implementations before any row is
// read.
//
// The existential dual's examples are the mirror of the universal one's: the
// relation that satisfies "every row is not negative" refutes "some row is
// negative", and the relation that refutes the universal rule holds the
// witness for the existential one. The empty relation is the sharpest pair —
// the universal form holds of no rows and the existential form is refuted by
// no rows.
func nonNegativeExamples() string {
	return "# 単価の例\n\n" +
		"<!-- tei: cases of sales.every_amount_at_least_zero expecting satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.every_amount_at_least_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n| 2.5 |\n\n" +
		"<!-- tei: cases of sales.every_amount_at_least_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| -0.01 |\n\n" +
		"<!-- tei: cases of sales.some_amount_negative expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_amount_negative expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| -0.01 |\n\n" +
		"<!-- tei: cases of sales.some_amount_negative expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n| 2.5 |\n"
}

func nonNegativeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.every_amount_at_least_zero\n    use: tei.number.every-non-negative\n"+
		"  - operator: sales.some_amount_negative\n    use: tei.number.some-negative\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-every-non-negative.tei.md"),
		[]byte(nonNegativeDocument+"\n"+nonNegativeExamples()), 0o644); err != nil {
		t.Fatal(err)
	}
	// The rule is used by the Application that `tei view` reads, so the read
	// reports it beside the rules the reference Workspace already has.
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
		anchor+"    uses validation sales.order.lines.every_amount_at_least_zero\n"+
			"    uses validation sales.order.lines.some_amount_negative\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the operator's own examples and then answers the
// question for the rows PostgreSQL returned.
func TestAnEveryNonNegativeRowRuleIsAnsweredFromPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL row read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != nonNegativeDatabase {
		t.Fatal("refusing to modify database without explicit disposable database confirmation")
	}
	db := openNonNegativeDatabase(t, dsn)
	// This test creates the table it reads: the other real-DB tests drop theirs,
	// so a table left behind by an earlier test is not relied on.
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{UnitPriceNullable: true})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 1050, 1, 'A-100', 2, 10),
		(2, 1050, 2, 'B-200', 0, 0),
		(3, 1050, 3, 'C-300', 1, 2.5),
		(4, 1051, 1, 'A-100', 2, 10),
		(5, 1051, 2, 'B-200', 1, -0.01)`); err != nil {
		t.Fatalf("cannot insert the amount rows: %v", err)
	}

	binary := buildCLIForLifecycle(t)
	root := nonNegativeWorkspace(t)
	// The examples are checked against the implementation the Workspace selects,
	// so validate failing here would mean the implementation and the operator's
	// stated meaning disagree before any row is read.
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the every-non-negative rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order.lines.every_amount_at_least_zero"
	const someRuleID = "sales.order.lines.some_amount_negative"
	for _, tc := range []struct {
		order  string
		lines  int
		answer string
		some   string
		why    string
	}{
		{order: "1050", lines: 3, answer: "satisfied", some: "not-satisfied",
			why: "amounts 10, 0 and 2.5 are all not negative, so no row is a witness for the existential dual"},
		{order: "1051", lines: 2, answer: "not-satisfied", some: "satisfied",
			why: "line 2 holds -0.01, which refutes the universal rule and is the witness for the existential one"},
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
			for _, want := range []struct {
				rule, answer string
			}{{ruleID, tc.answer}, {someRuleID, tc.some}} {
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("%s is absent from perRelation: %+v", want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s %s=%q, independently expected %q (%s)",
						tc.order, want.rule, answer, want.answer, tc.why)
				}
			}
		})
	}
}

// openNonNegativeDatabase opens the disposable database the workflow creates and
// refuses to touch any other one.
func openNonNegativeDatabase(t *testing.T, dsn string) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != nonNegativeDatabase {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actual, err)
	}
	return db
}
