package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `tei.text.some-empty` and `tei.text.some-different-from` are the existential
// duals of `every-non-empty` and `every-same-as` (decision section 18). Before
// them the text type had only its universal forms, so "some line holds an empty
// code" and "some line's code differs from the expected one" could not be
// written as rules.
//
// No absent mapping is declared on purpose: the existential operators state
// none, because reading an absent text as the empty text would turn a row the
// author never wrote into a witness of "some row is empty".
//
// The rows this test inserts, and the answer each rule must give:
//
//	order 1070: code 'A-100', ''      -> some-empty satisfied, some-different-from satisfied
//	order 1071: code 'A-100', 'A-100' -> some-empty not-satisfied, some-different-from satisfied
//	order 1072: code 'B-200', 'C-300' -> some-empty not-satisfied, some-different-from satisfied
//	order 1073: no lines             -> both not-satisfied (no witness)
//
// The `other` column holds 'A-100' on every row, so `some-different-from` holds
// on any row whose code is not 'A-100' and is refuted only when every row holds
// exactly that text.
//
// The expectations are read from those rows, not from the CLI.

const textExistentialDatabase = "tei_destination_order_e2e"

const textExistentialDocument = "# 明細のコード\n\n" +
	"```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.some_empty_code:\n" +
	"  takes value: text of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"operator sales.some_other_code:\n" +
	"  takes value: text of each row\n" +
	"  takes other: text of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_empty_code:\n" +
	"  sales.order_line.code_text is sales.some_empty_code per sales.order.lines\n" +
	"\n" +
	"rule sales.order.lines.some_other_code:\n" +
	"  sales.order_line.code_text is sales.some_other_code other: sales.order_line.expected_code per sales.order.lines\n" +
	"```\n"

// textExistentialExamples states the empty relation and the row shapes this
// test asks about, so `tei validate` checks both implementations against the
// meaning the declaration states before any row is read.
func textExistentialExamples() string {
	return "# コードの例\n\n" +
		"<!-- tei: cases of sales.some_empty_code expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_empty_code expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| \"A-100\" |\n| \"\" |\n\n" +
		"<!-- tei: cases of sales.some_empty_code expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| \"A-100\" |\n| \"B-200\" |\n\n" +
		"<!-- tei: cases of sales.some_other_code expecting not-satisfied over no rows -->\n" +
		"| value | other |\n| --- | --- |\n\n" +
		"<!-- tei: cases of sales.some_other_code expecting satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"B-200\" | \"A-100\" |\n\n" +
		"<!-- tei: cases of sales.some_other_code expecting not-satisfied -->\n" +
		"| value | other |\n| --- | --- |\n" +
		"| \"A-100\" | \"A-100\" |\n"
}

// textExistentialFixture seeds the two text columns and returns the CLI binary
// the product path uses.
func textExistentialFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL text existential read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != textExistentialDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", textExistentialDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != textExistentialDatabase {
		t.Fatalf("expected %q, got %q: %v", textExistentialDatabase, actual, err)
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
			(1, 1070, 1, 'A-100', 2, 100, 'A-100', 'A-100'),
			(2, 1070, 2, 'B-200', 1, 250, '',      'A-100'),
			(3, 1071, 1, 'A-100', 2, 100, 'A-100', 'A-100'),
			(4, 1071, 2, 'B-200', 1, 250, 'A-100', 'B-200'),
			(5, 1072, 1, 'A-100', 2, 100, 'B-200', 'A-100'),
			(6, 1072, 2, 'B-200', 1, 250, 'C-300', 'A-100')
	`); err != nil {
		t.Fatalf("cannot seed the text rows: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to
	// them shows up as a wrong expectation rather than as a silently
	// different read.
	var emptyCodes, differingCodes, order1070, order1071, order1072 int
	if err := db.QueryRow(`select
			count(*) filter (where code_text = ''),
			count(*) filter (where code_text <> expected_code),
			count(*) filter (where order_id = 1070),
			count(*) filter (where order_id = 1071),
			count(*) filter (where order_id = 1072)
		from public.order_lines`).Scan(&emptyCodes, &differingCodes, &order1070, &order1071, &order1072); err != nil {
		t.Fatal(err)
	}
	if emptyCodes != 1 || differingCodes != 4 || order1070 != 2 || order1071 != 2 || order1072 != 2 {
		t.Fatalf("the seeded rows state empty=%d differing=%d orders 1070/1071/1072=%d/%d/%d, not 1/4/2/2/2",
			emptyCodes, differingCodes, order1070, order1071, order1072)
	}
	return buildCLIForLifecycle(t), dsn
}

// textExistentialWorkspace copies the reference Workspace, declares the two
// text attributes the rules read, and writes the operators and rules.
func textExistentialWorkspace(t *testing.T) string {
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

	// The Query has to return the columns; without them the reader would
	// report the attributes as not read, which is a different state from
	// "no value".
	installOrderLineResultColumns(t, root,
		[2]string{"code_text", "sales.order_line.code_text"},
		[2]string{"expected_code", "sales.order_line.expected_code"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_empty_code\n    use: tei.text.some-empty\n"+
		"  - operator: sales.some_other_code\n    use: tei.text.some-different-from\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-text-existential.tei.md"),
		[]byte(textExistentialDocument+"\n"+textExistentialExamples()), 0o644); err != nil {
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
			"    uses validation sales.order.lines.some_empty_code\n"+
			"    uses validation sales.order.lines.some_other_code\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the operators' own examples and then answers both
// existential questions for the rows PostgreSQL returned.
func TestTextExistentialDualsDecideRealPostgresRows(t *testing.T) {
	binary, dsn := textExistentialFixture(t)
	root := textExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the text existential rules: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		someEmpty  = "sales.order.lines.some_empty_code"
		someDiffer = "sales.order.lines.some_other_code"
	)
	for _, tc := range []struct {
		order  string
		rows   int
		empty  string
		differ string
		why    string
	}{
		{order: "1070", rows: 2, empty: "satisfied", differ: "satisfied",
			why: "line 2 holds the empty text, and it also differs from the expected 'A-100'"},
		{order: "1071", rows: 2, empty: "not-satisfied", differ: "satisfied",
			why: "no line holds an empty text, but line 2 holds 'A-100' against a differing expected value"},
		{order: "1072", rows: 2, empty: "not-satisfied", differ: "satisfied",
			why: "no line holds an empty text; both lines differ from the expected 'A-100'"},
		{order: "1073", rows: 0, empty: "not-satisfied", differ: "not-satisfied",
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
			}{{someEmpty, tc.empty}, {someDiffer, tc.differ}} {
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
