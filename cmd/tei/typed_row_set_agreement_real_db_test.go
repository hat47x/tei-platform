package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// typedRowSetWorkspace installs one rule from each typed row-set family the Go
// target lowers: day, presence, text, truth, number range and any. It adds the
// boolean column those rules read to the reference Workspace.
func typedRowSetWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	edits := []struct{ path, old, replacement string }{
		{filepath.Join("semantic", "sales", "order.tei"),
			"    attribute shippedOn type std.date\n",
			"    attribute shippedOn type std.date\n    attribute settled type std.boolean\n"},
		{filepath.Join("databases", "sales-core", "persistence", "order-line.tei"),
			"    primary-key sales.order_line.order_line_id\n",
			"    primary-key sales.order_line.order_line_id\n    column sales.order_line.settled -> settled storage boolean optional\n"},
		{filepath.Join("databases", "sales-core", "query-realizations", "order-line-find-by-order.sql"),
			"    shipped_on\n",
			"    shipped_on,\n    settled\n"},
		{filepath.Join("databases", "sales-core", "query-realizations", "order-line-find-by-order.tei"),
			"        column shipped_on -> sales.order_line.shipped_on\n",
			"        column shipped_on -> sales.order_line.shipped_on\n        column settled -> sales.order_line.settled\n"},
	}
	for _, edit := range edits {
		content, err := os.ReadFile(filepath.Join(root, edit.path))
		if err != nil {
			t.Fatalf("cannot read %s: %v", edit.path, err)
		}
		if !strings.Contains(string(content), edit.old) {
			t.Fatalf("%s has no anchored %q", edit.path, edit.old)
		}
		edited := strings.Replace(string(content), edit.old, edit.replacement, 1)
		if err := os.WriteFile(filepath.Join(root, edit.path), []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	document := "# 型付きの行集合比較\n\n```tei\n" +
		"namespace sales\n\n" +
		"operator sales.every_not_before:\n" +
		"  takes value: date of each row\n" +
		"  takes deadline: date of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_not_after:\n" +
		"  takes value: date of each row\n" +
		"  takes cutoff: date of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_present:\n" +
		"  takes value: presence of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_absent:\n" +
		"  takes value: presence of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.every_non_empty:\n" +
		"  takes value: text of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_same_as:\n" +
		"  takes value: text of each row\n" +
		"  takes other: text\n" +
		"  refutes on some rows\n\n" +
		"operator sales.every_is_true:\n" +
		"  takes value: truth of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_is_false:\n" +
		"  takes value: truth of each row\n" +
		"  confirms on some rows\n\n" +
		"operator sales.every_within:\n" +
		"  takes value: number of each row\n" +
		"  takes low: number of each row\n" +
		"  takes high: number of each row\n" +
		"  refutes on some rows\n\n" +
		"operator sales.some_outside:\n" +
		"  takes value: number of each row\n" +
		"  takes low: number of each row\n" +
		"  takes high: number of each row\n" +
		"  confirms on some rows\n\n" +

		"rule sales.order_line.shipped_not_before_april:\n" +
		"  sales.order_line.shipped_on is sales.every_not_before deadline: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order_line.shipped_not_after_april:\n" +
		"  sales.order_line.shipped_on is sales.every_not_after cutoff: 2026-04-01 per sales.order.lines\n\n" +
		"rule sales.order.lines.every_line_present:\n" +
		"  sales.order_line.shipped_on is sales.every_present per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_absent:\n" +
		"  sales.order_line.shipped_on is sales.some_absent per sales.order.lines\n\n" +
		"rule sales.order.lines.item_code_non_empty:\n" +
		"  sales.order_line.item_code is sales.every_non_empty per sales.order.lines\n\n" +
		"rule sales.order.lines.item_code_same_as_m100:\n" +
		"  sales.order_line.item_code is sales.every_same_as other: \"M-100\" per sales.order.lines\n\n" +
		"rule sales.order.lines.every_line_settled:\n" +
		"  sales.order_line.settled is sales.every_is_true per sales.order.lines\n\n" +
		"rule sales.order.lines.some_line_unsettled:\n" +
		"  sales.order_line.settled is sales.some_is_false per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_within_2_10:\n" +
		"  sales.order_line.quantity is sales.every_within low: 2 high: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_outside_2_10:\n" +
		"  sales.order_line.quantity is sales.some_outside low: 2 high: 10 per sales.order.lines\n\n" +
		"operator sales.any_every_same_as:\n" +
		"  takes value: any of each row\n" +
		"  takes other: any\n" +
		"  refutes on some rows\n\n" +
		"rule sales.order_line.quantity_same_as_ten:\n" +
		"  sales.order_line.quantity is sales.any_every_same_as other: 10 per sales.order.lines\n\n" +
		"rule sales.order_line.quantity_same_as_item_code:\n" +
		"  sales.order_line.quantity is sales.any_every_same_as other: sales.order_line.item_code per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-typed-row-set.tei.md"), []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "tei.workspace.yaml")
	manifestData, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	addition := "  - operator: sales.every_not_before\n    use: tei.day.every-not-before\n" +
		"  - operator: sales.every_not_after\n    use: tei.day.every-not-after\n" +
		"  - operator: sales.every_present\n    use: tei.presence.every-present\n" +
		"  - operator: sales.some_absent\n    use: tei.presence.some-absent\n" +
		"  - operator: sales.every_non_empty\n    use: tei.text.every-non-empty\n" +
		"  - operator: sales.every_same_as\n    use: tei.text.every-same-as\n" +
		"  - operator: sales.every_is_true\n    use: tei.truth.every-is-true\n" +
		"  - operator: sales.some_is_false\n    use: tei.truth.some-is-false\n" +
		"  - operator: sales.every_within\n    use: tei.number.every-within\n" +
		"  - operator: sales.some_outside\n    use: tei.number.some-outside\n" +
		"  - operator: sales.any_every_same_as\n    use: tei.any.every-same-as\n"
	if err := os.WriteFile(manifest, []byte(string(manifestData)+addition), 0o644); err != nil {
		t.Fatal(err)
	}
	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if !strings.Contains(string(application), anchor) {
		t.Fatalf("%s has no anchored uses validation", applicationPath)
	}
	edited := strings.Replace(string(application), anchor, anchor+
		"    uses validation sales.order_line.shipped_not_before_april\n"+
		"    uses validation sales.order_line.shipped_not_after_april\n"+
		"    uses validation sales.order.lines.every_line_present\n"+
		"    uses validation sales.order.lines.some_line_absent\n"+
		"    uses validation sales.order.lines.item_code_non_empty\n"+
		"    uses validation sales.order.lines.item_code_same_as_m100\n"+
		"    uses validation sales.order.lines.every_line_settled\n"+
		"    uses validation sales.order.lines.some_line_unsettled\n"+
		"    uses validation sales.order_line.quantity_within_2_10\n"+
		"    uses validation sales.order_line.quantity_outside_2_10\n"+
		"    uses validation sales.order_line.quantity_same_as_ten\n"+
		"    uses validation sales.order_line.quantity_same_as_item_code\n", 1)
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheViewAndTheGeneratedApplicationAgreeOnTypedRowSets reads the same rows
// through the product view and through an application generated from the same
// Workspace. Both must answer every typed family with the same state, and an
// undecided answer must carry the same reason.
func TestTheViewAndTheGeneratedApplicationAgreeOnTypedRowSets(t *testing.T) {
	binary, dsn := typedRowSetFixture(t)
	root := typedRowSetWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace did not validate: code=%d stdout=%s stderr=%s",
			validated.code, validated.stdout, validated.stderr)
	}
	rules := []string{
		"sales.order_line.shipped_not_before_april",
		"sales.order_line.shipped_not_after_april",
		"sales.order.lines.every_line_present",
		"sales.order.lines.some_line_absent",
		"sales.order.lines.item_code_non_empty",
		"sales.order.lines.item_code_same_as_m100",
		"sales.order.lines.every_line_settled",
		"sales.order.lines.some_line_unsettled",
		"sales.order_line.quantity_within_2_10",
		"sales.order_line.quantity_outside_2_10",
		"sales.order_line.quantity_same_as_ten",
		"sales.order_line.quantity_same_as_item_code",
	}
	application := buildNoOverlapApplication(t, root,
		"sales_core/sales_core.order_line/find_by_order/sql/postgres", rules...)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()

	// The expected answers are written from the meaning of the rules and the
	// Seed, not read back from either path.
	for _, tc := range []struct {
		order   string
		answers map[string]string
		reasons map[string]string
	}{
		{"4701", map[string]string{
			"sales.order_line.shipped_not_before_april":   "satisfied",
			"sales.order_line.shipped_not_after_april":    "not-satisfied",
			"sales.order.lines.every_line_present":        "satisfied",
			"sales.order.lines.some_line_absent":          "not-satisfied",
			"sales.order.lines.item_code_non_empty":       "satisfied",
			"sales.order.lines.item_code_same_as_m100":    "satisfied",
			"sales.order.lines.every_line_settled":        "not-satisfied",
			"sales.order.lines.some_line_unsettled":       "satisfied",
			"sales.order_line.quantity_within_2_10":       "satisfied",
			"sales.order_line.quantity_outside_2_10":      "not-satisfied",
			"sales.order_line.quantity_same_as_ten":       "satisfied",
			"sales.order_line.quantity_same_as_item_code": "not-satisfied",
		}, nil},
		{"4702", map[string]string{
			"sales.order_line.shipped_not_before_april":   "not-satisfied",
			"sales.order_line.shipped_not_after_april":    "satisfied",
			"sales.order.lines.every_line_present":        "satisfied",
			"sales.order.lines.some_line_absent":          "not-satisfied",
			"sales.order.lines.item_code_non_empty":       "satisfied",
			"sales.order.lines.item_code_same_as_m100":    "not-satisfied",
			"sales.order.lines.every_line_settled":        "satisfied",
			"sales.order.lines.some_line_unsettled":       "not-satisfied",
			"sales.order_line.quantity_within_2_10":       "satisfied",
			"sales.order_line.quantity_outside_2_10":      "not-satisfied",
			"sales.order_line.quantity_same_as_ten":       "not-satisfied",
			"sales.order_line.quantity_same_as_item_code": "not-satisfied",
		}, nil},
		{"4703", map[string]string{
			"sales.order_line.shipped_not_before_april":   "satisfied",
			"sales.order_line.shipped_not_after_april":    "satisfied",
			"sales.order.lines.every_line_present":        "satisfied",
			"sales.order.lines.some_line_absent":          "not-satisfied",
			"sales.order.lines.item_code_non_empty":       "satisfied",
			"sales.order.lines.item_code_same_as_m100":    "satisfied",
			"sales.order.lines.every_line_settled":        "satisfied",
			"sales.order.lines.some_line_unsettled":       "not-satisfied",
			"sales.order_line.quantity_within_2_10":       "satisfied",
			"sales.order_line.quantity_outside_2_10":      "not-satisfied",
			"sales.order_line.quantity_same_as_ten":       "satisfied",
			"sales.order_line.quantity_same_as_item_code": "satisfied",
		}, nil},
		{"4704", map[string]string{
			"sales.order_line.shipped_not_before_april":   "undecided",
			"sales.order_line.shipped_not_after_april":    "undecided",
			"sales.order.lines.every_line_present":        "not-satisfied",
			"sales.order.lines.some_line_absent":          "satisfied",
			"sales.order.lines.item_code_non_empty":       "satisfied",
			"sales.order.lines.item_code_same_as_m100":    "satisfied",
			"sales.order.lines.every_line_settled":        "undecided",
			"sales.order.lines.some_line_unsettled":       "undecided",
			"sales.order_line.quantity_within_2_10":       "satisfied",
			"sales.order_line.quantity_outside_2_10":      "not-satisfied",
			"sales.order_line.quantity_same_as_ten":       "satisfied",
			"sales.order_line.quantity_same_as_item_code": "not-satisfied",
		}, map[string]string{
			"sales.order_line.shipped_not_before_april": "value-null (attribute sales.order_line.shipped_on)",
			"sales.order_line.shipped_not_after_april":  "value-null (attribute sales.order_line.shipped_on)",
			"sales.order.lines.every_line_settled":      "value-null (attribute sales.order_line.settled)",
			"sales.order.lines.some_line_unsettled":     "value-null (attribute sales.order_line.settled)",
		}},
	} {
		report, got := runRowScopedProductView(t, binary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		for rule, want := range tc.answers {
			if got := read.PerRelation[rule]; got != want {
				t.Fatalf("order %s view %s=%q, independently expected %q", tc.order, rule, got, want)
			}
		}
		if len(tc.reasons) != 0 {
			for rule, want := range tc.reasons {
				if got := read.PerRelationUndecided[rule]; got != want {
					t.Fatalf("order %s view %s reason=%q, expected %q", tc.order, rule, got, want)
				}
			}
		}

		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		for rule, want := range tc.answers {
			if got := body.Answers[rule]; got != want {
				t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
					tc.order, rule, got, want, body.Answers, body.Reasons)
			}
			if reason, held := read.PerRelationUndecided[rule]; held {
				if body.Reasons[rule] != reason {
					t.Fatalf("order %s generated %s reason=%q, the view reports %q",
						tc.order, rule, body.Reasons[rule], reason)
				}
			}
		}
	}
}

// typedRowSetFixture seeds the typed rows on the disposable database.
func typedRowSetFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL typed row-set agreement not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != noOverlapDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", noOverlapDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("cannot initialize the isolated PostgreSQL database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"settled boolean"}})
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on, settled)
		values
			(1, 4701, 1, 'M-100', 10, 10, '2026-04-05', false),
			(2, 4702, 1, 'M-200', 5, 10, '2026-03-20', true),
			(3, 4704, 1, 'M-100', 10, 10, null, null)
	`); err != nil {
		t.Fatalf("cannot seed the typed rows: %v", err)
	}
	var seeded int
	if err := db.QueryRow(`select count(*) from public.order_lines where order_id = 4703`).Scan(&seeded); err != nil {
		t.Fatal(err)
	}
	if seeded != 0 {
		t.Fatalf("order 4703 should hold no lines, holds %d", seeded)
	}
	return buildCLIForLifecycle(t), dsn
}
