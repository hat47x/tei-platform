package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `tei.any.some-same-as` and `tei.any.some-different-from` are the existential
// duals of `every-different-from` and `every-same-as` (decision section 18).
// Before them the `any` type had only its universal forms, so "some line's code
// is the expected one" and "some line's code differs from the expected one"
// could not be written as rules.
//
// The two duals must not be confused: `some-same-as` is the dual of
// `every-different-from`, and `some-different-from` is the dual of
// `every-same-as`. A relation where every row agrees with the expected code
// therefore has a witness for `some-same-as` and none for
// `some-different-from`.
//
// The rows this test inserts, and the answer each rule must give:
//
//	order 1080: code A-100, A-100  -> some-same-as satisfied, some-different-from not-satisfied
//	order 1081: code A-100, B-200  -> some-same-as satisfied, some-different-from satisfied
//	order 1082: code B-200, C-300  -> some-same-as not-satisfied, some-different-from satisfied
//	order 1083: no lines           -> both not-satisfied (no witness)
//
// The expected code is 'A-100' on every row, so a row whose code is 'A-100'
// witnesses "some row is the same" and a row whose code is anything else
// witnesses "some row differs".
//
// The expectations are read from those rows, not from the CLI.

const anyExistentialDatabase = "tei_destination_order_e2e"

const anyExistentialDocument = "# 明細のコード（any）\n\n" +
	"```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.some_code_is_expected:\n" +
	"  takes value: any of each row\n" +
	"  takes other: any of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_code_differs:\n" +
	"  takes value: any of each row\n" +
	"  takes other: any of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_code_is_expected:\n" +
	"  sales.order_line.code_text is sales.some_code_is_expected other: sales.order_line.expected_code per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_code_differs:\n" +
	"  sales.order_line.code_text is sales.some_code_differs other: sales.order_line.expected_code per sales.order.lines\n" +
	"```\n"

// anyExistentialExamples states the empty relation and the row shapes this
// test asks about, so `tei validate` checks both implementations against the
// meaning the declaration states before any row is read.
func anyExistentialExamples() string {
	return "# コードの例（any）\n\n" +
		"<!-- tei: cases of sales.some_code_is_expected expecting not-satisfied over no rows -->\n" +
		"| value | other |\n| --- | --- |\n\n" +
		"<!-- tei: cases of sales.some_code_is_expected expecting satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"B-200\" | \"A-100\" |\n| \"A-100\" | \"A-100\" |\n\n" +
		"<!-- tei: cases of sales.some_code_is_expected expecting not-satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"B-200\" | \"A-100\" |\n| \"C-300\" | \"A-100\" |\n\n" +
		"<!-- tei: cases of sales.some_code_differs expecting not-satisfied over no rows -->\n" +
		"| value | other |\n| --- | --- |\n\n" +
		"<!-- tei: cases of sales.some_code_differs expecting satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"A-100\" | \"A-100\" |\n| \"B-200\" | \"A-100\" |\n\n" +
		"<!-- tei: cases of sales.some_code_differs expecting not-satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"A-100\" | \"A-100\" |\n| \"A-100\" | \"A-100\" |\n"
}

// anyExistentialFixture seeds the two text columns and returns the CLI binary
// the product path uses. The values arrive as `any` because the rule reads them
// as `any`, and an `any` value keeps the type it was read as.
func anyExistentialFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL any existential read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != anyExistentialDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", anyExistentialDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != anyExistentialDatabase {
		t.Fatalf("expected %q, got %q: %v", anyExistentialDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"code_text varchar", "expected_code varchar"}})
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, code_text, expected_code)
		values
			(1, 1080, 1, 'A-100', 2, 100, 'A-100', 'A-100'),
			(2, 1080, 2, 'B-200', 1, 250, 'A-100', 'A-100'),
			(3, 1081, 1, 'A-100', 2, 100, 'A-100', 'A-100'),
			(4, 1081, 2, 'B-200', 1, 250, 'B-200', 'A-100'),
			(5, 1082, 1, 'A-100', 2, 100, 'B-200', 'A-100'),
			(6, 1082, 2, 'B-200', 1, 250, 'C-300', 'A-100')
	`); err != nil {
		t.Fatalf("cannot seed the any rows: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to
	// them shows up as a wrong expectation rather than as a silently
	// different read.
	var sameCodes, differentCodes, order1080, order1081, order1082 int
	if err := db.QueryRow(`select
			count(*) filter (where code_text = expected_code),
			count(*) filter (where code_text <> expected_code),
			count(*) filter (where order_id = 1080),
			count(*) filter (where order_id = 1081),
			count(*) filter (where order_id = 1082)
		from public.order_lines`).Scan(&sameCodes, &differentCodes, &order1080, &order1081, &order1082); err != nil {
		t.Fatal(err)
	}
	if sameCodes != 3 || differentCodes != 3 || order1080 != 2 || order1081 != 2 || order1082 != 2 {
		t.Fatalf("the seeded rows state same=%d different=%d orders 1080/1081/1082=%d/%d/%d, not 3/3/2/2/2",
			sameCodes, differentCodes, order1080, order1081, order1082)
	}
	return buildCLIForLifecycle(t), dsn
}

// anyExistentialWorkspace copies the reference Workspace, declares the two
// text attributes the rules read as `any`, and writes the operators and rules.
func anyExistentialWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	installOrderLinePersistenceColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
		[2]string{"expected_code", "sales.order_line.expected_code"},
	)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+
			"    attribute codeText type std.text\n"+
			"    attribute expectedCode type std.text\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	installOrderLineResultColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
		[2]string{"expected_code", "sales.order_line.expected_code"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_code_is_expected\n    use: tei.any.some-same-as\n"+
		"  - operator: sales.some_code_differs\n    use: tei.any.some-different-from\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-any-existential.tei.md"),
		[]byte(anyExistentialDocument+"\n"+anyExistentialExamples()), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(appContent), anchor,
		anchor+
			"    uses validation sales.order.lines.some_code_is_expected\n"+
			"    uses validation sales.order.lines.some_code_differs\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the operators' own examples and then answers both
// existential questions for the rows PostgreSQL returned.
func TestAnyExistentialDualsDecideRealPostgresRows(t *testing.T) {
	binary, dsn := anyExistentialFixture(t)
	root := anyExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the any existential rules: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		someSame   = "sales.order.lines.some_code_is_expected"
		someDiffer = "sales.order.lines.some_code_differs"
	)
	for _, tc := range []struct {
		order  string
		rows   int
		same   string
		differ string
		why    string
	}{
		{order: "1080", rows: 2, same: "satisfied", differ: "not-satisfied",
			why: "both lines hold the expected 'A-100', so every row witnesses sameness and none witnesses difference"},
		{order: "1081", rows: 2, same: "satisfied", differ: "satisfied",
			why: "one line holds the expected code and one differs, so each question has its own witness"},
		{order: "1082", rows: 2, same: "not-satisfied", differ: "satisfied",
			why: "no line holds the expected code, so only the difference question has a witness"},
		{order: "1083", rows: 0, same: "not-satisfied", differ: "not-satisfied",
			why: "the empty relation holds no witness for either question"},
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
			if len(read.Rows) != tc.rows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.rows)
			}
			for _, want := range []struct {
				rule, answer string
			}{{someSame, tc.same}, {someDiffer, tc.differ}} {
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("%s is absent from perRelation: %+v", want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("order=%s %s=%q (undecided=%v), independently expected %q (%s)",
						tc.order, want.rule, answer, read.PerRelationUndecided, want.answer, tc.why)
				}
			}
		})
	}
}
