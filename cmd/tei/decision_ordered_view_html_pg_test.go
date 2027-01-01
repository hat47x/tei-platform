package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The HTML form of a read and the JSON form describe one read (§86). This test
// runs the read the ordered-decision PostgreSQL test runs over the same
// disposable database, and asks for the HTML form, so the page is rendered
// from rows that came from a real database while ordered decisions are applied
// beside the rules.
//
// The page states each decision's per-row answer, as the JSON read does (§89),
// and it does not turn an undecided row into a claim of an unapplied decision.

func TestOrderedDecisionPageRendersRealPostgresReadWithoutClaimingUnapplied(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the ordered decision real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != "tei_browse_read_e2e" {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != "tei_browse_read_e2e" {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeOrderedDecisionSources(t, workspaceRoot)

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
		t.Fatalf("the Workspace with the ordered decisions did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// Order 1001: every line has a quantity, so both decisions are applied (the
	// JSON test asserts this). The page renders the same read.
	page := readOrderLinesHTMLWithDecisions(t, binary, workspaceRoot, "1001")
	if !strings.Contains(page, "order_entry.order_lines") {
		t.Fatalf("the page is not the read of the pattern:\n%s", excerptForTest(page, "order_entry"))
	}
	if strings.Contains(page, "当てなかった決定") {
		t.Fatalf("the page claims a decision went unapplied, but both decisions were applied:\n%s",
			excerptForTest(page, "当てなかった決定"))
	}
	// Lines 1 and 2 (quantity 2 and 0) are band 1, which answers 10. Line 3
	// (quantity 5) is outside the earlier decision, so the later one has no band.
	const rate10 = `<td>sales.final_rate</td><td>matched</td><td>10</td><td>rows 1</td>`
	const noBand = `<td>sales.final_rate</td><td>undecided</td><td></td><td>not read: band</td>`
	for line, want := range map[string]string{"1": rate10, "2": rate10, "3": noBand} {
		if section := pageRowForTest(t, page, line); strings.Count(section, "<td>sales.final_rate</td>") != 1 || !strings.Contains(section, want) {
			t.Errorf("order 1001, line %s: want %s in:\n%s", line, want, section)
		}
	}

	// Order 1002: line 4 (quantity 3) is band 1. Line 5 (quantity 12) is outside
	// the earlier decision, and an undecided row is not an unapplied decision.
	page1002 := readOrderLinesHTMLWithDecisions(t, binary, workspaceRoot, "1002")
	if strings.Contains(page1002, "当てなかった決定") {
		t.Fatalf("the page claims a decision went unapplied for order 1002, but the undecided row is the decision being applied:\n%s",
			excerptForTest(page1002, "当てなかった決定"))
	}
	for line, want := range map[string]string{"4": rate10, "5": noBand} {
		if section := pageRowForTest(t, page1002, line); !strings.Contains(section, want) {
			t.Errorf("order 1002, line %s: want %s in:\n%s", line, want, section)
		}
	}

	// A SQL NULL quantity is undecided through the JSON read (§90.4). The page
	// renders the same read, and again the undecided row is not an unapplied
	// decision.
	if _, err := db.Exec("alter table public.order_lines alter column quantity drop not null"); err != nil {
		t.Fatalf("cannot allow a null quantity in the disposable database: %v", err)
	}
	if _, err := db.Exec("update public.order_lines set quantity = null where order_line_id = 3"); err != nil {
		t.Fatalf("cannot set quantity to null on line 3: %v", err)
	}
	nullPage := readOrderLinesHTMLWithDecisions(t, binary, workspaceRoot, "1001")
	if strings.Contains(nullPage, "当てなかった決定") {
		t.Fatalf("the page claims a decision went unapplied for a null quantity, but the undecided row is the decision being applied:\n%s",
			excerptForTest(nullPage, "当てなかった決定"))
	}
	const noQuantity = `<td>sales.quantity_band</td><td>undecided</td><td></td><td>no value: quantity</td>`
	for _, line := range []string{"1", "2", "3"} {
		if section := pageRowForTest(t, nullPage, line); strings.Contains(section, noQuantity) != (line == "3") {
			t.Errorf("only line 3 has no quantity, but line %s says:\n%s", line, section)
		}
	}
	// has_quantity is derived, so the page names the rule that stayed open and
	// does not send the reader to a column the Query should return.
	const openRule = `<td>sales.line_charge</td><td>undecided</td><td></td><td>has_quantity not derived: rule sales.order_line.quantity_positive is undecided</td>`
	for _, line := range []string{"1", "2", "3"} {
		if section := pageRowForTest(t, nullPage, line); strings.Contains(section, openRule) != (line == "3") {
			t.Errorf("only line 3 leaves the rule open, but line %s says:\n%s", line, section)
		}
	}
}

// pageRowForTest returns what the page says about one row: from its heading to
// the next heading.
func pageRowForTest(t *testing.T, page, key string) string {
	t.Helper()
	_, section, found := strings.Cut(page, "<h3>"+key+"</h3>")
	if !found {
		t.Fatalf("the page has no row %s:\n%s", key, page)
	}
	section, _, _ = strings.Cut(section, "<h")
	return section
}

// readOrderLinesHTMLWithDecisions runs the same read the JSON test runs, and
// asks for the HTML form, returning the page.
func readOrderLinesHTMLWithDecisions(t *testing.T, binary, root, order string) string {
	t.Helper()
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id="+order,
		"-format", "html",
	)
	if got.code != 0 {
		t.Fatalf("order=%s: CLI failed: code=%d stdout=%s stderr=%s", order, got.code, got.stdout, got.stderr)
	}
	return got.stdout
}

// excerptForTest returns the lines of the page that surround a word, so a
// failure names what the page actually said instead of printing the whole page.
func excerptForTest(page, word string) string {
	for _, line := range strings.Split(page, "\n") {
		if strings.Contains(line, word) {
			return line
		}
	}
	return "(the word does not appear)"
}
