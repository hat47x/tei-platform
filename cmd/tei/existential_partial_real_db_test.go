package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The existential duals were decided on rows PostgreSQL returned with
// `coverage: complete`. The `partial` path — a relation that was only partly
// read — was fixed only by synthetic tests, because none of the six
// existential real-database tests named `partial` at all (measured: the string
// appears 0 times in every one of them).
//
// The rule the partial path implements is the duality's other half: a witness
// that was seen settles the rule whatever else is unknown, exactly as a
// counterexample does for `refutes on some rows`. A read that saw no witness
// cannot settle the rule, because an unread row may still hold one.
//
// This test narrows the Query's SQL so PostgreSQL returns fewer rows than the
// relation holds, and checks both halves against `coverage: partial`:
//
//	 order 1100, three lines: unit_price 100, NULL, 0
//	   excluded line 3 (price 0) -> partial, the two read rows hold a price
//	     -> some-present satisfied (a witness was read)
//	   excluded lines 2 and 3     -> partial, one read row holds a price
//	     -> some-present satisfied
//	   excluded line 1 (price 100)-> partial, the read rows hold no price
//	     -> some-present undecided (an unread row may hold one)
//
// The expectations are written from those rows and from the rule's meaning,
// not read back from the CLI.

const existentialPartialDatabase = "tei_destination_order_e2e"

// existentialPartialWorkspace copies the reference Workspace and installs one
// existential rule over the order's lines. Only the `some-present` rule is
// used here: the point is the partial path for a witness, not the duality
// (which the complete-coverage test already fixes).
func existentialPartialWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	document := "# 単価の有無（一部読み）\n\n" +
		"受注の明細のどれかに、単価の値があることを述べる。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.some_price_stated:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order.lines.some_price_stated:\n" +
		"  sales.order_line.unit_price is sales.some_price_stated per sales.order.lines\n\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-exist-partial.tei.md"),
		[]byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_price_stated\n    use: tei.presence.some-present\n")
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(content), anchor,
		anchor+"    uses validation sales.order.lines.some_price_stated\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// existentialPartialNarrow returns a copy of root whose detail Query drops the
// rows named by the SQL predicate, so the read covers only part of the
// relation. The predicate is appended to the Query's own WHERE clause.
func existentialPartialNarrow(t *testing.T, root, predicate string) string {
	t.Helper()
	limited := t.TempDir()
	copyTreeForDestination(t, root, limited)
	sourcePath := filepath.Join(limited, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	const where = "WHERE order_id = :order_id"
	limitedSQL := replaceOnce(t, string(source), where, where+" AND "+predicate)
	if err := os.WriteFile(sourcePath, []byte(limitedSQL), 0o644); err != nil {
		t.Fatal(err)
	}
	return limited
}

// TestAnExistentialRuleDecidesAPartlyReadRelation fixes the partial path of the
// existential dual against real PostgreSQL rows.
func TestAnExistentialRuleDecidesAPartlyReadRelation(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL existential partial read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != existentialPartialDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", existentialPartialDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != existentialPartialDatabase {
		t.Fatalf("expected %q, got %q: %v", existentialPartialDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{UnitPriceNullable: true})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	// One order, three lines. The prices are the source of the expectations:
	// line 1 holds a value, line 2 holds none, line 3 holds a value.
	if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
		values
			(1, 1100, 1, 'A-100', 2, 100),
			(2, 1100, 2, 'B-200', 3, null),
			(3, 1100, 3, 'C-300', 4, 0)
		`); err != nil {
		t.Fatalf("cannot seed the detail rows: %v", err)
	}
	var rows, priced int
	if err := db.QueryRow(`select count(*), count(*) filter (where unit_price is not null)
		from public.order_lines where order_id = 1100`).Scan(&rows, &priced); err != nil {
		t.Fatal(err)
	}
	if rows != 3 || priced != 2 {
		t.Fatalf("the seeded rows state %d rows, %d priced, not 3/2", rows, priced)
	}

	binary := buildCLIForLifecycle(t)
	base := existentialPartialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", base); validated.code != 0 {
		t.Fatalf("the Workspace carrying the existential rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order.lines.some_price_stated"
	for _, tc := range []struct {
		name      string
		predicate string
		wantRows  []string
		answer    string
		why       string
	}{
		{
			name:      "the excluded line held a value, the read rows still do",
			predicate: "order_line_id <> 3",
			wantRows:  []string{"1", "2"},
			answer:    "satisfied",
			why:       "line 1 was read and holds a price; a witnessed row settles the rule whatever else is unknown",
		},
		{
			name:      "only the unpriced line was read",
			predicate: "order_line_id <> 1",
			wantRows:  []string{"2", "3"},
			answer:    "satisfied",
			why:       "line 3 was read and holds a price; the unread line 1 cannot undo the witness",
		},
		{
			name:      "the only priced line was excluded",
			predicate: "order_line_id <> 3 AND order_line_id <> 1",
			wantRows:  []string{"2"},
			answer:    "undecided",
			why:       "no read row holds a price, and the unread lines may hold one; only reading every row could refute the rule",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := existentialPartialNarrow(t, base, tc.predicate)
			if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
				t.Fatalf("the narrowed Workspace did not validate: %s%s", validated.stdout, validated.stderr)
			}
			report, got := runRowScopedProductView(t, binary, root, "1100")
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			// The narrowing is what makes the read partial; the answer's meaning
			// only holds once that is true.
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial: the Query was narrowed to drop rows", read.Coverage)
			}
			if len(read.Rows) != len(tc.wantRows) {
				t.Fatalf("rows=%d, want %d", len(read.Rows), len(tc.wantRows))
			}
			for i, key := range tc.wantRows {
				if read.Rows[i].Key != key {
					t.Fatalf("row %d key=%q, want %q", i, read.Rows[i].Key, key)
				}
			}

			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[ruleID]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s: undecided=%v, want reason relation-partially-read (%s)", ruleID, read.PerRelationUndecided, tc.why)
				}
				// The report states the rule in PerRelation with the word
				// undecided and repeats the reason in PerRelationUndecided, so
				// the presence of the key is not itself an answer.
				if answer := read.PerRelation[ruleID]; answer != "undecided" {
					t.Fatalf("%s=%q, want the word undecided (%s)", ruleID, answer, tc.why)
				}
				return
			}
			answer, present := read.PerRelation[ruleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", ruleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", ruleID, answer, tc.answer, tc.why)
			}
			if reason, held := read.PerRelationUndecided[ruleID]; held {
				t.Fatalf("%s is also reported undecided (%q): %+v", ruleID, reason, read.PerRelationUndecided)
			}
		})
	}
}
