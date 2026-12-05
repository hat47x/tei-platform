package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `tei.truth.some-is-true` and `tei.truth.some-is-false` are the existential
// duals of `every-is-false` and `every-is-true` (decision section 18). Before
// them the truth type had only its universal forms, so "some line is settled"
// and "some line is not settled" could not be written as rules.
//
// No absent mapping is declared here on purpose: the existential operators
// state none, because reading an absent truth as `false` would turn a row the
// author never wrote into a counterexample of "some row is true".
//
// The rows this test inserts, and the answer each rule must give:
//
//	order 1060: settled true, false   -> some-is-true satisfied, some-is-false satisfied
//	order 1061: settled true, true    -> some-is-true satisfied, some-is-false not-satisfied
//	order 1062: settled false, false  -> some-is-true not-satisfied, some-is-false satisfied
//	order 1063: no lines              -> both not-satisfied (no witness)
//
// An order whose every line holds true refutes "some row is false", and one
// whose every line holds false refutes "some row is true"; the empty relation
// refutes both. The expectations are read from those rows, not from the CLI.

const truthExistentialDatabase = "tei_destination_order_e2e"

const truthExistentialDocument = "# 明細の確定\n\n" +
	"```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.some_settled:\n" +
	"  takes value: truth of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_settled:\n" +
	"  sales.order_line.settled is sales.some_settled per sales.order.lines\n" +
	"\n" +
	"operator sales.some_unsettled:\n" +
	"  takes value: truth of each row\n" +
	"  confirms on some rows\n" +
	"\n" +
	"rule sales.order.lines.some_unsettled:\n" +
	"  sales.order_line.settled is sales.some_unsettled per sales.order.lines\n" +
	"```\n"

// truthExistentialExamples states the empty relation and the three row shapes
// this test asks about, so `tei validate` checks both implementations against
// the meaning the declaration states before any row is read.
func truthExistentialExamples() string {
	return "# 確定の例\n\n" +
		"<!-- tei: cases of sales.some_settled expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_settled expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| true |\n| false |\n\n" +
		"<!-- tei: cases of sales.some_settled expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| false |\n| false |\n\n" +
		"<!-- tei: cases of sales.some_unsettled expecting not-satisfied over no rows -->\n" +
		"| value |\n| --- |\n\n" +
		"<!-- tei: cases of sales.some_unsettled expecting satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| true |\n| false |\n\n" +
		"<!-- tei: cases of sales.some_unsettled expecting not-satisfied -->\n" +
		"| value |\n| --- |\n" +
		"| true |\n| true |\n"
}

// truthExistentialFixture seeds a nullable truth column and returns the CLI
// binary the product path uses.
func truthExistentialFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL truth existential read not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != truthExistentialDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", truthExistentialDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != truthExistentialDatabase {
		t.Fatalf("expected %q, got %q: %v", truthExistentialDatabase, actual, err)
	}
	if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
		t.Fatal(err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{Extra: []string{"settled boolean"}})
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines"); err != nil {
			t.Errorf("cannot clean up disposable order lines: %v", err)
		}
	})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, settled)
		values
			(1, 1060, 1, 'A-100', 2, 100, true),
			(2, 1060, 2, 'B-200', 1, 250, false),
			(3, 1061, 1, 'A-100', 2, 100, true),
			(4, 1061, 2, 'B-200', 1, 250, true),
			(5, 1062, 1, 'A-100', 2, 100, false),
			(6, 1062, 2, 'B-200', 1, 250, false)
	`); err != nil {
		t.Fatalf("cannot seed the truth rows: %v", err)
	}
	// The seeded values are the source of the expectations, so a change to
	// them shows up as a wrong expectation rather than as a silently
	// different read.
	var trues, falses, order1060, order1061, order1062 int
	if err := db.QueryRow(`select
			count(*) filter (where settled),
			count(*) filter (where not settled),
			count(*) filter (where order_id = 1060),
			count(*) filter (where order_id = 1061),
			count(*) filter (where order_id = 1062)
		from public.order_lines`).Scan(&trues, &falses, &order1060, &order1061, &order1062); err != nil {
		t.Fatal(err)
	}
	if trues != 3 || falses != 3 || order1060 != 2 || order1061 != 2 || order1062 != 2 {
		t.Fatalf("the seeded rows state trues=%d falses=%d orders 1060/1061/1062=%d/%d/%d, not 3/3/2/2/2",
			trues, falses, order1060, order1061, order1062)
	}
	return buildCLIForLifecycle(t), dsn
}

// truthExistentialWorkspace copies the reference Workspace, declares the
// nullable truth attribute the rules read, and writes the operators and rules.
func truthExistentialWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	installOrderLinePersistenceColumns(t, root,
		[2]string{"settled", "sales.order_line.settled"},
	)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute settled type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The Query has to return the column; without it the reader would report
	// the attribute as not read, which is a different state from "no value".
	installOrderLineResultColumns(t, root,
		[2]string{"settled", "sales.order_line.settled"},
	)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	addAuthoringManifestSections(t, manifest, "languages:\n  - tei.authoring/v1\n"+
		"implementations:\n"+
		"  - operator: sales.some_settled\n    use: tei.truth.some-is-true\n"+
		"  - operator: sales.some_unsettled\n    use: tei.truth.some-is-false\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-truth-existential.tei.md"),
		[]byte(truthExistentialDocument+"\n"+truthExistentialExamples()), 0o644); err != nil {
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
			"    uses validation sales.order.lines.some_settled\n"+
			"    uses validation sales.order.lines.some_unsettled\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The shipped CLI accepts the operators' own examples and then answers both
// existential questions for the rows PostgreSQL returned.
func TestTruthExistentialDualsDecideRealPostgresRows(t *testing.T) {
	binary, dsn := truthExistentialFixture(t)
	root := truthExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the truth existential rules: %s%s",
			validated.stdout, validated.stderr)
	}

	const (
		someTrue  = "sales.order.lines.some_settled"
		someFalse = "sales.order.lines.some_unsettled"
	)
	for _, tc := range []struct {
		order string
		rows  int
		some  string
		other string
		why   string
	}{
		{order: "1060", rows: 2, some: "satisfied", other: "satisfied",
			why: "the two lines hold true and false, so each existential question has a witness"},
		{order: "1061", rows: 2, some: "satisfied", other: "not-satisfied",
			why: "both lines hold true, so no row is a witness for 'some row is false'"},
		{order: "1062", rows: 2, some: "not-satisfied", other: "satisfied",
			why: "both lines hold false, so no row is a witness for 'some row is true'"},
		{order: "1063", rows: 0, some: "not-satisfied", other: "not-satisfied",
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
			}{{someTrue, tc.some}, {someFalse, tc.other}} {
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
