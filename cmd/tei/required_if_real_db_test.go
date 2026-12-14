package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `required-if` is the other shipped validation kind with no real-database test:
// counting the `cmd/tei` files whose names end in `_pg_test.go` or
// `_real_db_test.go` and that name `required if` gives zero. The decision exists
// (internal/semantic/validationeval/reading.go, decideRequiredIf) and the product
// reaches it (validationread.Detail.Decide asks it of every row), but every test
// of it so far builds the two presence values in Go.
//
// The rule under test: "the discount reason is required when the discount holds a
// value". decideRequiredIf states four cases, and this test reads all four off
// real rows:
//
//	the required attribute holds a value -> satisfied, whatever the trigger is
//	the trigger holds nothing            -> satisfied, whatever the required one is
//	the trigger holds a value and the
//	  required attribute holds nothing   -> not-satisfied
//	a value that was not read            -> undecided
//
// The first case is the one that makes the rule an implication rather than a
// conjunction: a reason with no discount is fine.
//
// The expectations are written from the seeded rows and that meaning, not read
// back from the run.

const requiredIfDatabase = "tei_destination_order_e2e"

const requiredIfRuleID = "sales.order.lines.reason_required_with_discount"

// requiredIfWorkspace copies the reference Workspace and declares a
// `required-if` rule whose two attributes are stored as nullable columns, so a
// row can hold neither, either, or both.
func requiredIfWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// `unit_price` already exists in the reference persistence and the read, and
	// the fixture can make it nullable. It plays the trigger. A second nullable
	// column plays the required attribute; `shipped_on` is already there as an
	// optional date, which a presence rule can read.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute shippedOn type std.date\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute reasonOn type std.date\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLinePeriodColumnsForRequiredIf(t, root,
		[2]string{"reason_on", "sales.order_line.reason_on"})
	installOrderLineResultColumns(t, root,
		[2]string{"reason_on", "sales.order_line.reason_on"})

	document := "# 割引の条件付き必須\n\n" +
		"割引の値があるなら、理由の日付も要る。理由だけがあるのは構わない。\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"rule " + requiredIfRuleID + ":\n" +
		"  sales.order_line.reason_on is required if sales.order_line.unit_price\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-required-if.tei.md"),
		[]byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation "+requiredIfRuleID+"\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// installOrderLinePeriodColumnsForRequiredIf adds the nullable date the rule
// needs as its required attribute. It is written as `date optional` because the
// rule is about a value being absent.
func installOrderLinePeriodColumnsForRequiredIf(t *testing.T, root string, columns ...[2]string) {
	t.Helper()
	path := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const anchor = "    primary-key sales.order_line.order_line_id\n"
	if strings.Count(text, anchor) != 1 {
		t.Fatalf("persistence of sales.order_line does not hold %q exactly once", anchor)
	}
	var added strings.Builder
	added.WriteString(anchor)
	for _, column := range columns {
		added.WriteString("    column " + column[1] + " -> " + column[0] + " storage date optional\n")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(text, anchor, added.String(), 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestARequiredIfRuleIsDecidedFromRealPostgresRows fixes all four cases of the
// implication against rows PostgreSQL returned.
func TestARequiredIfRuleIsDecidedFromRealPostgresRows(t *testing.T) {
	binary, dsn := requiredIfFixture(t)
	root := requiredIfWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the required-if rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		name   string
		order  string
		rows   int
		answer string
		why    string
	}{
		{
			name: "a discount and a reason", order: "1300", rows: 2,
			answer: "satisfied",
			why:    "both rows hold a trigger and a required value, so each row satisfies the implication",
		},
		{
			name: "a reason and no discount", order: "1301", rows: 2,
			answer: "satisfied",
			why:    "a required value satisfies the rule whatever the trigger holds; one of the two rows also has no discount",
		},
		{
			name: "a discount and no reason", order: "1302", rows: 2,
			// One row is the violation and the other satisfies: the rule is
			// asked of each row, so the answers are not uniform for this order.
			answer: "mixed",
			why:    "row 5 holds a trigger and no required value (the violation) and row 6 holds both",
		},
		{
			name: "neither", order: "1303", rows: 2,
			answer: "satisfied",
			why:    "no trigger means the rule does not speak about these rows, so both satisfy it",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			if read.Coverage != "complete" {
				t.Fatalf("coverage=%q, want complete", read.Coverage)
			}
			if len(read.Rows) != tc.rows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.rows)
			}
			// A required-if rule is asked of each row, so the answer is stated per
			// row. The probe showed the relation map does not carry it.
			if len(read.PerRow) != tc.rows {
				t.Fatalf("perRow holds %d rows, want %d", len(read.PerRow), tc.rows)
			}
			answers := make(map[string]int)
			for _, rowAnswers := range read.PerRow {
				answer, present := rowAnswers[requiredIfRuleID]
				if !present {
					t.Fatalf("%s is absent from a row's answers: %+v", requiredIfRuleID, read.PerRow)
				}
				answers[answer]++
			}
			if tc.answer == "mixed" {
				// The order states one violation and one satisfied row.
				if answers["not-satisfied"] != 1 || answers["satisfied"] != 1 {
					t.Fatalf("row answers=%v, independently expected one violation and one satisfied row (%s)",
						answers, tc.why)
				}
				return
			}
			if answers[tc.answer] != tc.rows {
				t.Fatalf("row answers=%v, independently expected every row to be %q (%s)",
					answers, tc.answer, tc.why)
			}
		})
	}
}

// requiredIfFixture seeds the rows for the four cases. Each order states one
// presence combination across its two rows, so the relation answer is not an
// accident of a single row.
func requiredIfFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL required-if read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != requiredIfDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", requiredIfDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != requiredIfDatabase {
		t.Fatalf("expected %q, got %q: %v", requiredIfDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{
		UnitPriceNullable: true,
		Extra:             []string{"reason_on date"},
	})
	//	1300: discount+reason, discount+reason      -> both rows satisfy
	//	1301: reason only, discount+reason          -> the first row satisfies by the required value
	//	1302: discount only, discount+reason        -> the first row is the violation
	//	1303: neither, neither                       -> no trigger, so the rule is silent
	if _, err := db.Exec(`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price,
			 shipped_on, reason_on)
		values
			(1, 1300, 1, 'M-100', 1, 10, null, '2026-04-01'),
			(2, 1300, 2, 'M-100', 1, 20, null, '2026-04-02'),
			(3, 1301, 1, 'M-100', 1, null, null, '2026-04-01'),
			(4, 1301, 2, 'M-100', 1, 20,   null, '2026-04-02'),
			(5, 1302, 1, 'M-100', 1, 10,   null, null),
			(6, 1302, 2, 'M-100', 1, 20,   null, '2026-04-02'),
			(7, 1303, 1, 'M-100', 1, null, null, null),
			(8, 1303, 2, 'M-100', 1, null, null, null)
	`); err != nil {
		t.Fatalf("cannot seed the required-if rows: %v", err)
	}
	// The seed is the source of the expectations.
	var discountAndReason, reasonOnly, discountOnly, neither int
	if err := db.QueryRow(`select
			(select count(*) from public.order_lines where order_id = 1300),
			(select count(*) from public.order_lines where order_id = 1301),
			(select count(*) from public.order_lines where order_id = 1302),
			(select count(*) from public.order_lines where order_id = 1303)
		from public.order_lines limit 1`).Scan(&discountAndReason, &reasonOnly, &discountOnly, &neither); err != nil {
		t.Fatal(err)
	}
	if discountAndReason != 2 || reasonOnly != 2 || discountOnly != 2 || neither != 2 {
		t.Fatalf("the seeded rows state 1300=%d 1301=%d 1302=%d 1303=%d, not 2/2/2/2",
			discountAndReason, reasonOnly, discountOnly, neither)
	}
	return buildCLIForLifecycle(t), dsn
}

// TestARequiredIfRuleIsUndecidedWhenTheTriggerWasNotRead fixes the undecided
// path of the same rule: when the trigger's value was not fetched and the required
// attribute holds nothing, neither "the rule does not apply" nor "the rule is
// broken" can be said. The trigger might hold a value (making it a violation) or
// it might not (making the rule silent), and the read does not say which.
//
// This is the one case of decideRequiredIf the four seeded orders do not reach.
// It is made by leaving the trigger out of the Query, which is the product's own
// distinction between "the table holds a value" and "the read brought it back".
func TestARequiredIfRuleIsUndecidedWhenTheTriggerWasNotRead(t *testing.T) {
	binary, _ := requiredIfFixture(t)
	root := requiredIfWorkspace(t)
	removeQueryColumn(t, root, "unit_price", "sales.order_line.unit_price")
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose read omits the trigger did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	// Order 1302's second row holds a reason and a discount; with the discount
	// unread it satisfies by the required value, which is the first case. Order
	// 1303's rows hold neither: with the discount unread, whether the rule speaks
	// is unknown.
	report, got := runRowScopedProductView(t, binary, root, "1303")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if len(read.PerRow) != 2 {
		t.Fatalf("perRow holds %d rows, want 2", len(read.PerRow))
	}
	for key, rowAnswers := range read.PerRow {
		answer, present := rowAnswers[requiredIfRuleID]
		if !present {
			t.Fatalf("row %s has no answer for %s: %+v", key, requiredIfRuleID, rowAnswers)
		}
		if answer != "undecided" {
			t.Fatalf("row %s answer=%q, want undecided: the trigger was not read and the required value is absent",
				key, answer)
		}
	}

	// The same rows with the trigger read answer satisfied: the rule is silent
	// because the trigger holds nothing. That contrast is what shows the
	// undecided answer above comes from the unread trigger and not from some
	// other reason the read could give.
	readRoot := requiredIfWorkspace(t)
	reportRead, gotRead := runRowScopedProductView(t, binary, readRoot, "1303")
	if gotRead.code != 0 || reportRead.Result == nil {
		t.Fatalf("CLI failed on the fully read Workspace: %s%s", gotRead.stdout, gotRead.stderr)
	}
	for key, rowAnswers := range reportRead.Result.PerRow {
		if answer := rowAnswers[requiredIfRuleID]; answer != "satisfied" {
			t.Fatalf("row %s answer=%q with the trigger read, want satisfied: no trigger means the rule is silent",
				key, answer)
		}
	}
}
