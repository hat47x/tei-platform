package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// The sign and zero row operators (decision section 18) lower to Go, and the
// generated application answers them from a real read. What was never shown is
// that the two product paths — `tei view` and the generated application — say
// the same sentence for the same rows, on the same Workspace, for the same
// rules. The typed row-set agreement test covers the day, presence, text,
// truth, number-range and any families; these four are the remaining ones.
//
// The answers are written by hand from the rule's meaning and the seed, before
// either path is run:
//
//	every-non-negative  ∀x. x ≥ 0     every-non-zero  ∀x. x ≠ 0
//	some-negative       ∃x. x < 0     some-zero       ∃x. x = 0
//
// A row that holds no value is not a value: it leaves the answer open and
// keeps its own reason (`value-null`), unless the rule declares
// `absent as zero` and names that mapping — and then only a null is read as
// zero, never a value the read did not bring back.
const unaryRowDatabase = "tei_destination_order_e2e"

// The five rules this test asks about, in the order the Workspace declares
// them. The first two read the unit price, the other three read the quantity,
// so a missing value on each column is exercised on its own.
const (
	unaryPriceEveryNonNegative      = "sales.order_line.price_every_non_negative"
	unaryPriceEveryNonNegativeZero  = "sales.order_line.price_every_non_negative_absent_zero"
	unaryQuantityEveryNonZero       = "sales.order_line.quantity_every_non_zero"
	unaryQuantitySomeZero           = "sales.order_line.quantity_some_zero"
	unaryPriceEveryNonNegativeRules = "sales.order_line.price_some_negative"
)

// unaryRowDocument declares the four sign and zero operators, their rules and
// the `absent as zero` variant of the universal one. The rules are used by the
// Application `tei view` reads, so both paths answer them.
const unaryRowDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.every_non_negative:\n" +
	"  takes value: number of each row\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.every_non_negative_absent_zero:\n" +
	"  takes value: number of each row absent as zero\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.every_non_zero:\n" +
	"  takes value: number of each row\n" +
	"  refutes on some rows\n" +
	"\n" +
	"operator sales.some_zero:\n" +
	"  takes value: number of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_negative:\n" +
	"  takes value: number of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order_line.price_every_non_negative:\n" +
	"  sales.order_line.unit_price is sales.every_non_negative per sales.order.lines\n" +
	"\n" +
	"rule sales.order_line.price_every_non_negative_absent_zero:\n" +
	"  sales.order_line.unit_price is sales.every_non_negative_absent_zero per sales.order.lines\n" +
	"\n" +
	"rule sales.order_line.quantity_every_non_zero:\n" +
	"  sales.order_line.quantity is sales.every_non_zero per sales.order.lines\n" +
	"\n" +
	"rule sales.order_line.quantity_some_zero:\n" +
	"  sales.order_line.quantity is sales.some_zero per sales.order.lines\n" +
	"\n" +
	"rule sales.order_line.price_some_negative:\n" +
	"  sales.order_line.unit_price is sales.some_negative per sales.order.lines\n" +
	"```\n"

// unaryRowExamples states the meaning of the four operators beside them, so
// `tei validate` checks each selected implementation before any row is read.
// The empty relation is the sharpest case: a universal form holds of no rows
// and an existential one is refuted by no rows.
func unaryRowExamples() string {
	return "# 符号とゼロの例\n\n" +
		"<!-- tei: cases of sales.every_non_negative expecting satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.every_non_negative expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n| 2.5 |\n\n" +
		"<!-- tei: cases of sales.every_non_negative expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| -0.01 |\n\n" +
		"<!-- tei: cases of sales.every_non_negative_absent_zero expecting satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.every_non_negative_absent_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n\n" +
		"<!-- tei: cases of sales.every_non_negative_absent_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| -0.01 |\n\n" +
		"<!-- tei: cases of sales.every_non_zero expecting satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.every_non_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 2.5 |\n\n" +
		"<!-- tei: cases of sales.every_non_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n\n" +
		"<!-- tei: cases of sales.some_zero expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_zero expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n\n" +
		"<!-- tei: cases of sales.some_zero expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 2.5 |\n\n" +
		"<!-- tei: cases of sales.some_negative expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_negative expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| -0.01 |\n\n" +
		"<!-- tei: cases of sales.some_negative expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| 10 |\n| 0 |\n| 2.5 |\n"
}

// unaryRowWorkspace installs the five rules on a copy of the reference
// Workspace, with the implementation each one selects.
func unaryRowWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.every_non_negative\n    use: tei.number.every-non-negative\n"+
		"  - operator: sales.every_non_negative_absent_zero\n    use: tei.number.every-non-negative\n"+
		"  - operator: sales.every_non_zero\n    use: tei.number.every-non-zero\n"+
		"  - operator: sales.some_zero\n    use: tei.number.some-zero\n"+
		"  - operator: sales.some_negative\n    use: tei.number.some-negative\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-unary-row-agreement.tei.md"),
		[]byte(unaryRowDocument+"\n"+unaryRowExamples()), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(content), anchor) != 1 {
		t.Fatalf("%s does not hold %q exactly once", application, anchor)
	}
	edited := strings.Replace(string(content), anchor,
		anchor+
			"    uses validation sales.order_line.price_every_non_negative\n"+
			"    uses validation sales.order_line.price_every_non_negative_absent_zero\n"+
			"    uses validation sales.order_line.quantity_every_non_zero\n"+
			"    uses validation sales.order_line.quantity_some_zero\n"+
			"    uses validation sales.order_line.price_some_negative\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// unaryRowAgreementRules lists the five rules in declaration order, so the
// generation and the expectations cannot name a different set.
func unaryRowAgreementRules() []string {
	return []string{
		unaryPriceEveryNonNegative,
		unaryPriceEveryNonNegativeZero,
		unaryQuantityEveryNonZero,
		unaryQuantitySomeZero,
		unaryPriceEveryNonNegativeRules,
	}
}

// unaryRowAgreementFixture seeds the rows and returns the shipped CLI. Both
// numeric columns are nullable, so one order holds no price and another holds
// no quantity.
func unaryRowAgreementFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL unary row agreement not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != unaryRowDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", unaryRowDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != unaryRowDatabase {
		t.Fatalf("expected %q, got %q: %v", unaryRowDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{QuantityNullable: true, UnitPriceNullable: true})
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 4001, 1, 'A-100', 0, -5),
		(2, 4002, 1, 'A-100', 2, 10),
		(3, 4002, 2, 'B-200', 3, 20),
		(4, 4004, 1, 'A-100', 1, null),
		(5, 4005, 1, 'A-100', null, 7),
		(6, 4006, 1, 'A-100', null, null),
		(7, 4006, 2, 'B-200', 0, -5),
		(8, 4007, 1, 'A-100', -2, 0)`); err != nil {
		t.Fatalf("cannot seed the amount rows: %v", err)
	}
	// The seed is the source of the expectations, so a change to it shows up as
	// a wrong expectation rather than as a silently different read.
	var empty, nullPrice, nullQuantity, mixedNull, mixedWitness, negativeQuantity int
	if err := db.QueryRow(`select
			count(*) filter (where order_id = 4003),
			count(*) filter (where order_id = 4004 and unit_price is null),
			count(*) filter (where order_id = 4005 and quantity is null),
			count(*) filter (where order_id = 4006 and quantity is null and unit_price is null),
			count(*) filter (where order_id = 4006 and quantity = 0 and unit_price < 0),
			count(*) filter (where order_id = 4007 and quantity < 0 and unit_price = 0)
		from public.order_lines`).Scan(&empty, &nullPrice, &nullQuantity, &mixedNull, &mixedWitness, &negativeQuantity); err != nil {
		t.Fatal(err)
	}
	if empty != 0 || nullPrice != 1 || nullQuantity != 1 || mixedNull != 1 || mixedWitness != 1 || negativeQuantity != 1 {
		t.Fatalf("the seeded rows state empty=%d nullPrice=%d nullQuantity=%d mixedNull=%d mixedWitness=%d negativeQuantity=%d, want 0/1/1/1/1/1",
			empty, nullPrice, nullQuantity, mixedNull, mixedWitness, negativeQuantity)
	}
	return buildCLIForLifecycle(t), dsn
}

// unaryRowExpectation is one order's hand-written expectation. reason names the
// prefix the two paths must report for an undecided rule; an empty reason means
// the rule was decided.
type unaryRowExpectation struct {
	order   string
	answers map[string]string
	reasons map[string]string
}

// unaryRowAgreementExpectations states the answer of every rule for every
// seeded order, from the rule's meaning and the rows above.
func unaryRowAgreementExpectations() []unaryRowExpectation {
	return []unaryRowExpectation{
		{order: "4001", answers: map[string]string{
			// quantity 0 and price -5: the zero refutes every-non-zero and is
			// the witness for some-zero; the negative price refutes
			// every-non-negative (with or without the absent mapping, which
			// only reads an absent price) and witnesses some-negative.
			unaryPriceEveryNonNegative:      "not-satisfied",
			unaryPriceEveryNonNegativeZero:  "not-satisfied",
			unaryQuantityEveryNonZero:       "not-satisfied",
			unaryQuantitySomeZero:           "satisfied",
			unaryPriceEveryNonNegativeRules: "satisfied",
		}},
		{order: "4002", answers: map[string]string{
			// quantities 2 and 3, prices 10 and 20: no zero and no negative, so
			// the universal forms hold and the existential ones are refuted.
			unaryPriceEveryNonNegative:      "satisfied",
			unaryPriceEveryNonNegativeZero:  "satisfied",
			unaryQuantityEveryNonZero:       "satisfied",
			unaryQuantitySomeZero:           "not-satisfied",
			unaryPriceEveryNonNegativeRules: "not-satisfied",
		}},
		{order: "4003", answers: map[string]string{
			// No rows: the universal forms hold of no rows, the existential
			// ones are refuted by no rows. The empty relation is not unknown.
			unaryPriceEveryNonNegative:      "satisfied",
			unaryPriceEveryNonNegativeZero:  "satisfied",
			unaryQuantityEveryNonZero:       "satisfied",
			unaryQuantitySomeZero:           "not-satisfied",
			unaryPriceEveryNonNegativeRules: "not-satisfied",
		}},
		{order: "4004", answers: map[string]string{
			// quantity 1 and a price the table does not hold. The price rules
			// keep the row's own reason: a null is a value that is absent, not
			// one read as zero. The rule that declares `absent as zero` reads
			// it, and zero is not negative. The quantity rules decide.
			unaryPriceEveryNonNegative:      "undecided",
			unaryPriceEveryNonNegativeZero:  "satisfied",
			unaryQuantityEveryNonZero:       "satisfied",
			unaryQuantitySomeZero:           "not-satisfied",
			unaryPriceEveryNonNegativeRules: "undecided",
		}, reasons: map[string]string{
			unaryPriceEveryNonNegative:      "value-null",
			unaryPriceEveryNonNegativeRules: "value-null",
		}},
		{order: "4005", answers: map[string]string{
			// price 7 and a quantity the table does not hold: the mirror of
			// 4004, so the quantity rules keep the row's own reason.
			unaryPriceEveryNonNegative:      "satisfied",
			unaryPriceEveryNonNegativeZero:  "satisfied",
			unaryQuantityEveryNonZero:       "undecided",
			unaryQuantitySomeZero:           "undecided",
			unaryPriceEveryNonNegativeRules: "not-satisfied",
		}, reasons: map[string]string{
			unaryQuantityEveryNonZero: "value-null",
			unaryQuantitySomeZero:     "value-null",
		}},
		{order: "4006", answers: map[string]string{
			// A null row cannot erase a decisive counterexample or witness
			// in another row of the same complete relation.
			unaryPriceEveryNonNegative:      "not-satisfied",
			unaryPriceEveryNonNegativeZero:  "not-satisfied",
			unaryQuantityEveryNonZero:       "not-satisfied",
			unaryQuantitySomeZero:           "satisfied",
			unaryPriceEveryNonNegativeRules: "satisfied",
		}},
		{order: "4007", answers: map[string]string{
			// A negative quantity is nonzero; an explicit zero price is
			// nonnegative and is not a negative-price witness.
			unaryPriceEveryNonNegative:      "satisfied",
			unaryPriceEveryNonNegativeZero:  "satisfied",
			unaryQuantityEveryNonZero:       "satisfied",
			unaryQuantitySomeZero:           "not-satisfied",
			unaryPriceEveryNonNegativeRules: "not-satisfied",
		}},
	}
}

// unaryRowApplication generates and builds the application for the unary row
// workspace, naming the reader and the rules the read can bring back.
func unaryRowApplication(t *testing.T, root string, rules ...string) string {
	t.Helper()
	return buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
		rules...)
}

// unaryRowQuantityRules are the rules whose Attribute the read brings back
// even when the price column is dropped from the Query.
func unaryRowQuantityRules() []string {
	return []string{unaryQuantityEveryNonZero, unaryQuantitySomeZero}
}

// TestTheViewAndTheGeneratedApplicationAgreeOnUnaryRowOperators reads the same
// rows through both product paths and compares every rule's answer, its
// undecided reason and the coverage. Neither path is the other's expectation:
// both are held against the hand-written table, and each undecided reason must
// be the same sentence on both sides.
func TestTheViewAndTheGeneratedApplicationAgreeOnUnaryRowOperators(t *testing.T) {
	cliBinary, dsn := unaryRowAgreementFixture(t)
	root := unaryRowWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the unary row rules did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	application := unaryRowApplication(t, root, unaryRowAgreementRules()...)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()

	for _, expected := range unaryRowAgreementExpectations() {
		t.Run("order "+expected.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, cliBinary, root, expected.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("view failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			if read.Coverage != "complete" {
				t.Fatalf("order %s view coverage=%q, want complete", expected.order, read.Coverage)
			}
			for rule, want := range expected.answers {
				if got := read.PerRelation[rule]; got != want {
					t.Fatalf("order %s view %s=%q, independently expected %q (answers=%v reasons=%v)",
						expected.order, rule, got, want, read.PerRelation, read.PerRelationUndecided)
				}
			}
			for rule, wantPrefix := range expected.reasons {
				reason, held := read.PerRelationUndecided[rule]
				if !held || !strings.HasPrefix(reason, wantPrefix) {
					t.Fatalf("order %s view %s reason=(%q,%t), independently expected %q",
						expected.order, rule, reason, held, wantPrefix)
				}
			}
			if len(read.PerRelationUndecided) != len(expected.reasons) {
				t.Fatalf("order %s view reports %d undecided reasons, independently expected %d: %v",
					expected.order, len(read.PerRelationUndecided), len(expected.reasons), read.PerRelationUndecided)
			}

			body := fetchRelationAnswers(t, server, expected.order)
			if body.Coverage != "complete" {
				t.Fatalf("order %s generated coverage=%q, want complete", expected.order, body.Coverage)
			}
			for rule, want := range expected.answers {
				if got := body.Answers[rule]; got != want {
					t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
						expected.order, rule, got, want, body.Answers, body.Reasons)
				}
			}
			for rule, wantPrefix := range expected.reasons {
				if got := body.Reasons[rule]; !strings.HasPrefix(got, wantPrefix) {
					t.Fatalf("order %s generated %s reason=%q, independently expected %q",
						expected.order, rule, got, wantPrefix)
				}
				// The undecided answer is about the Attribute the rule reads,
				// and both paths must name the same one.
				if got := body.Abouts[rule]; got != unaryRowAboutOf(rule) {
					t.Fatalf("order %s generated %s about=%q, independently expected %q",
						expected.order, rule, got, unaryRowAboutOf(rule))
				}
			}
			if len(body.Reasons) != len(expected.reasons) {
				t.Fatalf("order %s generated reports %d undecided reasons, independently expected %d: %v",
					expected.order, len(body.Reasons), len(expected.reasons), body.Reasons)
			}
			// The two reads must say the same sentence for an answer neither
			// could give: a reason that differs names a different state.
			for rule, viewReason := range read.PerRelationUndecided {
				if got := body.Reasons[rule]; got != viewReason {
					t.Fatalf("order %s %s: the view reports %q and the generated application %q; the two reads must say the same sentence",
						expected.order, rule, viewReason, got)
				}
			}
		})
	}
}

// unaryRowAboutOf names the Attribute a rule reads, so the undecided answer
// can be checked to be about that value and not about another one.
func unaryRowAboutOf(rule string) string {
	switch rule {
	case unaryPriceEveryNonNegative, unaryPriceEveryNonNegativeZero, unaryPriceEveryNonNegativeRules:
		return "sales.order_line.unit_price"
	case unaryQuantityEveryNonZero, unaryQuantitySomeZero:
		return "sales.order_line.quantity"
	}
	return ""
}

// TestTheViewAndTheGeneratedApplicationAgreeOnAnUnreadPrice removes the price
// column from the Query. The table still holds it, so the difference between
// "the table holds a value" and "the read brought it back" is exactly what the
// two paths must agree on: a value the read did not bring back is not a value,
// and it is never read as zero — `absent as zero` reads a null, not an unread
// column. The quantity rules decide the same way they did before.
func TestTheViewAndTheGeneratedApplicationAgreeOnAnUnreadPrice(t *testing.T) {
	cliBinary, dsn := unaryRowAgreementFixture(t)
	root := unaryRowWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// Dropping the column from both the SELECT list and the result block is
	// what makes the reader report the attribute as not fetched while the
	// table still holds it.
	removeQueryColumn(t, root, "unit_price", "sales.order_line.unit_price")
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose read omits the price did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const order = "4002"
	expected := map[string]string{
		unaryPriceEveryNonNegative:      "undecided",
		unaryPriceEveryNonNegativeZero:  "undecided",
		unaryQuantityEveryNonZero:       "satisfied",
		unaryQuantitySomeZero:           "not-satisfied",
		unaryPriceEveryNonNegativeRules: "undecided",
	}

	report, got := runRowScopedProductView(t, cliBinary, root, order)
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("view failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if read.Coverage != "complete" {
		t.Fatalf("order %s view coverage=%q, want complete: the rows were read, only the price was not", order, read.Coverage)
	}
	for rule, want := range expected {
		if got := read.PerRelation[rule]; got != want {
			t.Fatalf("order %s view %s=%q, independently expected %q (answers=%v reasons=%v)",
				order, rule, got, want, read.PerRelation, read.PerRelationUndecided)
		}
	}
	for rule := range expected {
		if unaryRowAboutOf(rule) != "sales.order_line.unit_price" {
			continue
		}
		reason, held := read.PerRelationUndecided[rule]
		if !held || !strings.HasPrefix(reason, "value-not-fetched") {
			t.Fatalf("order %s view %s reason=(%q,%t), independently expected value-not-fetched",
				order, rule, reason, held)
		}
	}
	if len(read.PerRelationUndecided) != 3 {
		t.Fatalf("the view reports %d undecided reasons, independently expected the three price rules: %v",
			len(read.PerRelationUndecided), read.PerRelationUndecided)
	}

	// The generator refuses rather than producing an application that would
	// answer "undecided" for every row: a generation that cannot read the
	// values its Rules ask about is stopped before anything is emitted, and
	// the refusal names the Attribute the reader does not bring back, so the
	// author knows which Query to fix. This is the boundary between the two
	// paths: the view can report a value the read did not carry, and the
	// generator will not ship an application that only reports that.
	if _, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    unaryRowAgreementRules(),
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	}); err == nil {
		t.Fatal("the generation accepted a reader that does not bring back the price")
	} else if !strings.Contains(err.Error(), "does not fill every Attribute") ||
		!strings.Contains(err.Error(), "sales.order_line.unit_price") {
		t.Fatalf("the refusal does not name the Attribute the reader omits: %v", err)
	}

	// The Rules whose Attribute the read still brings back lower and answer as
	// they did before, so the refusal is about the price and not about the
	// Workspace.
	application := unaryRowApplication(t, root, unaryRowQuantityRules()...)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	body := fetchRelationAnswers(t, server, order)
	if body.Coverage != "complete" {
		t.Fatalf("order %s generated coverage=%q, want complete", order, body.Coverage)
	}
	for rule, want := range map[string]string{
		unaryQuantityEveryNonZero: "satisfied",
		unaryQuantitySomeZero:     "not-satisfied",
	} {
		if got := body.Answers[rule]; got != want {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v)",
				order, rule, got, want, body.Answers)
		}
	}
	if len(body.Answers) != 2 {
		t.Fatalf("the application answers %d rules, independently expected the two quantity rules: %v",
			len(body.Answers), body.Answers)
	}
}
