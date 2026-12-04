package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `refutes on some rows` and `confirms on some rows` are duals: one row that
// refutes `every row holds` settles it, and one row that witnesses
// `some row holds` settles it (decision section 16). Before this test the
// existential half could not be written at all, so a rule about "some line
// states a price" had no way to be answered from a partly read relation.
//
// The rows this test inserts, and the answer each rule must give:
//
//	order 1041: unit_price NULL, 0      -> one line states a price
//	order 1042: unit_price NULL, NULL   -> no line states a price
//	order 1043: no lines                -> no line states a price
//
// The universal rule `every line states a price` answers the mirror of those:
// 1041 not-satisfied (one line holds none), 1042 not-satisfied, 1043 satisfied
// (true of no rows). The two rules therefore never answer satisfied on the same
// order except 1043, where they disagree — which is what makes the pair a
// check of the duality rather than two independent rules.
//
// The expected answers are written from those rows, not read back from the CLI.
func TestARowScopedExistentialPresenceRuleDecidesRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL presence read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{UnitPriceNullable: true})
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists public.order_lines") })
	if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
		values
			(1, 1041, 1, 'A-100', 2, null),
			(2, 1041, 2, 'B-200', 3, 0),
			(3, 1042, 1, 'A-100', 1, null),
			(4, 1042, 2, 'B-200', 4, null)
		`); err != nil {
		t.Fatalf("cannot seed the detail rows: %v", err)
	}
	// The states the expectations are read from are counted in SQL first, so a
	// mistake in the seed fails here rather than as a wrong expectation.
	var order1041Rows, order1041Priced, order1042Rows, order1042Priced int
	if err := db.QueryRow(`select
			count(*) filter (where order_id = 1041),
			count(*) filter (where order_id = 1041 and unit_price is not null),
			count(*) filter (where order_id = 1042),
			count(*) filter (where order_id = 1042 and unit_price is not null)
		from public.order_lines`).Scan(&order1041Rows, &order1041Priced, &order1042Rows, &order1042Priced); err != nil {
		t.Fatal(err)
	}
	if order1041Rows != 2 || order1041Priced != 1 || order1042Rows != 2 || order1042Priced != 0 {
		t.Fatalf("the seeded rows state order 1041 rows=%d priced=%d, order 1042 rows=%d priced=%d, not 2/1/2/0",
			order1041Rows, order1041Priced, order1042Rows, order1042Priced)
	}

	binary := buildCLIForLifecycle(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	installExistentialRowPresenceRule(t, root)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the existential row-presence rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const someRule = "sales.order.lines.some_price_stated"
	const everyRule = "sales.order.lines.every_price_stated"
	const someAbsentRule = "sales.order.lines.some_price_missing"
	const everyAbsentRule = "sales.order.lines.every_price_missing"
	for _, tc := range []struct {
		order       string
		rows        int
		some        string
		every       string
		someAbsent  string
		everyAbsent string
		why         string
	}{
		{order: "1041", rows: 2, some: "satisfied", every: "not-satisfied",
			someAbsent: "satisfied", everyAbsent: "not-satisfied",
			why: "one line holds a price and one holds none, so each rule is settled by the row the other rule's statement is about"},
		{order: "1042", rows: 2, some: "not-satisfied", every: "not-satisfied",
			someAbsent: "satisfied", everyAbsent: "satisfied",
			why: "no line holds a price, so there is no witness for the existential rule and every line is a witness for it"},
		{order: "1043", rows: 0, some: "not-satisfied", every: "satisfied",
			someAbsent: "not-satisfied", everyAbsent: "satisfied",
			why: "the empty relation holds no witness but also no counterexample, which is the one case where the duals disagree"},
	} {
		t.Run("order_"+tc.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("order=%s: CLI failed: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read == nil {
				t.Fatalf("order=%s: the report carried no result", tc.order)
			}
			if read.Coverage != "complete" {
				t.Fatalf("order=%s: coverage=%q, want complete", tc.order, read.Coverage)
			}
			if len(read.Rows) != tc.rows {
				t.Fatalf("order=%s: rows=%d, want %d", tc.order, len(read.Rows), tc.rows)
			}
			for _, want := range []struct {
				rule, answer string
			}{
				{someRule, tc.some}, {everyRule, tc.every},
				// The absence duals, answered from the same rows in the same
				// read. Their expectations are the mirror of the presence
				// pair's: a row with no price witnesses "some row holds no
				// value", and only a relation where every row holds one
				// refutes it.
				{someAbsentRule, tc.someAbsent}, {everyAbsentRule, tc.everyAbsent},
			} {
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("order=%s: %s is absent from perRelation: %+v", tc.order, want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s: %s=%q, independently expected %q (%s)", tc.order, want.rule, answer, want.answer, tc.why)
				}
				if _, undecided := read.PerRelationUndecided[want.rule]; undecided {
					t.Fatalf("order=%s: %s is also reported undecided: %+v", tc.order, want.rule, read.PerRelationUndecided)
				}
			}
		})
	}
}

// installExistentialRowPresenceRule adds the existential row-scoped presence
// operator, the rule that asks it of the order's lines, the shipped
// implementation the composition selects, and the Application's use of the
// rule. It also adds the universal rule so one test can read the two duals off
// the same rows.
func installExistentialRowPresenceRule(t *testing.T, root string) {
	t.Helper()
	document := "# 明細の単価（存在）\n\n" +
		"受注の明細のどれかに、単価の値があることを述べる。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.some_price_stated:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order.lines.some_price_stated:\n" +
		"  sales.order_line.unit_price is sales.some_price_stated per sales.order.lines\n\n" +
		"operator sales.every_price_stated:\n" +
		"  takes value: presence of each row\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order.lines.every_price_stated:\n" +
		"  sales.order_line.unit_price is sales.every_price_stated per sales.order.lines\n\n" +
		"operator sales.some_price_missing:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"rule sales.order.lines.some_price_missing:\n" +
		"  sales.order_line.unit_price is sales.some_price_missing per sales.order.lines\n\n" +
		"operator sales.every_price_missing:\n" +
		"  takes value: presence of each row\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order.lines.every_price_missing:\n" +
		"  sales.order_line.unit_price is sales.every_price_missing per sales.order.lines\n\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-row-presence-exists.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_price_stated\n    use: tei.presence.some-present\n"+
		"  - operator: sales.every_price_stated\n    use: tei.presence.every-present\n"+
		"  - operator: sales.some_price_missing\n    use: tei.presence.some-absent\n"+
		"  - operator: sales.every_price_missing\n    use: tei.presence.every-absent\n"+
		"")
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(appContent), anchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", anchor)
	}
	edited := strings.Replace(string(appContent), anchor,
		anchor+"    uses validation sales.order.lines.some_price_stated\n"+
			"    uses validation sales.order.lines.every_price_stated\n"+
			"    uses validation sales.order.lines.some_price_missing\n"+
			"    uses validation sales.order.lines.every_price_missing\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
}
