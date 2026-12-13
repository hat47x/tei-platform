package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The chain's answer, and the page a business reader gets for it, must be the
// same answer.
//
// §100 measured the five-deep chain's answers on real rows. §104 measured the
// page the `decide` command renders, over records written by hand. Neither
// measured the two together. This test reads the quantity of a real row from
// the disposable PostgreSQL database, decides the chain's far end (`sales.apex`)
// from that value, and compares the page's verdict with the verdict `tei view`
// computed for the same row of the same database.
//
// The page is Markdown: the assertion is made on the text a reader reads, not
// on a re-decoded struct, because the page is the artifact this test is about.
//
// A missing DSN skips the test. A skip is not a pass; the workflow that runs it
// rejects a skip that names the DSN.
func TestTheChainPageStatesWhatTheRealRowsDecide(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the chain page real PostgreSQL read was not run")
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

	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeFiveChainDecisionSources(t, workspaceRoot)

	binary := buildCLIForLifecycle(t)
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspaceRoot,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the five-deep chain did not validate: %s%s", validated.stdout, validated.stderr)
	}

	report := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")

	// The page for one line's far end, decided from the quantity that line
	// holds. The Expected is hand-written from the tables and the seed:
	// quantity 2 is in rate's 0..<4, so rate answers 1, then 10, 100, 1000,
	// and apex answers 10000 on its first row; quantity 5 is outside rate's
	// rows, so rate does not answer and every later decision is undecided.
	for _, tc := range []struct {
		line       string
		quantity   string
		outcome    string
		answer     string
		pageSays   []string
		pageDenies []string
	}{
		{
			line: "1", quantity: "2", outcome: "matched", answer: "10000",
			pageSays: []string{
				"- 結果: 一致（`matched`）",
				"- 答えた行: 1",
				"- 答え: `10000`",
				"| 1 | はい | band | \\[0, 5000) | 1000 | はい |",
				"`sales.top` の行 1 が `1000` と答え、`band` に渡しました。",
			},
		},
		{
			line: "3", quantity: "5", outcome: "undecided", answer: "",
			pageSays: []string{
				"- 結果: この記録では判定できません（`undecided`）。",
				"- 読み取っていない入力（not read）: band",
				"- `sales.top` は答えませんでした（`undecided`）。",
			},
			pageDenies: []string{"- 答えた行:", "- 答え:"},
		},
	} {
		t.Run("line "+tc.line, func(t *testing.T) {
			// The view's verdict for the same row and operator, read from the
			// same database. The page must not disagree with it.
			viewAnswer := report.Result.DecisionPerRow[tc.line]["sales.apex"]
			if viewAnswer.Outcome != tc.outcome {
				t.Fatalf("view line %s apex: outcome = %q, want %q", tc.line, viewAnswer.Outcome, tc.outcome)
			}
			if tc.answer != "" && viewAnswer.Answer != tc.answer {
				t.Fatalf("view line %s apex: answer = %q, want %q", tc.line, viewAnswer.Answer, tc.answer)
			}

			var quantity sql.NullString
			if err := db.QueryRow("select quantity from public.order_lines where order_line_id = " + tc.line).Scan(&quantity); err != nil {
				t.Fatalf("cannot read line %s: %v", tc.line, err)
			}
			if !quantity.Valid {
				t.Fatalf("line %s holds no quantity; the seed writes one", tc.line)
			}
			// The value the seed wrote, compared as a number: the numeric text
			// a driver returns is not the meaning (2, 2.0 and 2.000 are one
			// quantity), so the Expected is compared as a value.
			var matchesSeed bool
			if err := db.QueryRow("select quantity = $1::numeric from public.order_lines where order_line_id = $2",
				tc.quantity, tc.line).Scan(&matchesSeed); err != nil {
				t.Fatalf("cannot compare line %s to the seed: %v", tc.line, err)
			}
			if !matchesSeed {
				t.Fatalf("line %s quantity = %q, want the seed's %s", tc.line, quantity.String, tc.quantity)
			}

			page := runCLIProcessWithStreams(t, binary,
				"decide", "-workspace", workspaceRoot,
				"-operator", "sales.apex",
				"-values", "quantity="+quantity.String,
				"-format", "markdown",
			)
			if page.code != 0 {
				t.Fatalf("decide page failed: code=%d stdout=%s stderr=%s", page.code, page.stdout, page.stderr)
			}
			for _, want := range tc.pageSays {
				if !strings.Contains(page.stdout, want) {
					t.Errorf("the page does not say %q:\n%s", want, page.stdout)
				}
			}
			for _, deny := range tc.pageDenies {
				if strings.Contains(page.stdout, deny) {
					t.Errorf("the page says %q although the answer is %s:\n%s", deny, tc.outcome, page.stdout)
				}
			}
			// The page's verdict is the same word the view reported. The page
			// writes the outcome token, so a reader can compare them.
			if !strings.Contains(page.stdout, "`"+tc.outcome+"`") {
				t.Fatalf("the page does not state the outcome %q that the view reported:\n%s", tc.outcome, page.stdout)
			}
		})
	}

	// The line's quantity is then set to null: the database holds no value, the
	// view stays undecided, and the page must say which input had no value
	// rather than which input was not read.
	if _, err := db.Exec("alter table public.order_lines alter column quantity drop not null"); err != nil {
		t.Fatalf("cannot allow a null quantity in the disposable database: %v", err)
	}
	if _, err := db.Exec("update public.order_lines set quantity = null where order_line_id = 3"); err != nil {
		t.Fatalf("cannot set quantity to null on line 3: %v", err)
	}
	nullReport := readOrderLinesWithDecisions(t, binary, workspaceRoot, "1001")
	if got := nullReport.Result.DecisionPerRow["3"]["sales.apex"]; got.Outcome != "undecided" {
		t.Fatalf("view line 3 apex on null: outcome = %q, want undecided", got.Outcome)
	}
	var nullQuantity sql.NullString
	if err := db.QueryRow("select quantity from public.order_lines where order_line_id = 3").Scan(&nullQuantity); err != nil {
		t.Fatalf("cannot read the null quantity: %v", err)
	}
	if nullQuantity.Valid {
		t.Fatalf("the database still holds quantity %q; the null case was not set up", nullQuantity.String)
	}
	nullPage := runCLIProcessWithStreams(t, binary,
		"decide", "-workspace", workspaceRoot,
		"-operator", "sales.apex",
		"-values", "quantity=null",
		"-format", "markdown",
	)
	if nullPage.code != 0 {
		t.Fatalf("decide page on null failed: code=%d stdout=%s stderr=%s", nullPage.code, nullPage.stdout, nullPage.stderr)
	}
	for _, want := range []string{
		"- 結果: この記録では判定できません（`undecided`）。",
		"- 記録に値がない入力（no value）: quantity",
		"- 読み取っていない入力（not read）: band",
		"- `sales.top` は答えませんでした（`undecided`）。",
	} {
		if !strings.Contains(nullPage.stdout, want) {
			t.Errorf("the page for the null row does not say %q:\n%s", want, nullPage.stdout)
		}
	}
}
