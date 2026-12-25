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

// A standard business part binds one of its items to the Attribute a Rule
// reads. The binding states where the value is declared to come from; it does
// not change what the Rule means. Both product paths must therefore answer the
// Rule the same way from the same rows, and the generator must say whether it
// carries the function and the Validation the function names.
//
// The rows and the expected answers are written here, before either path runs. The
// Rule is relation-scoped (unique line numbers within an order), so both paths
// answer it for the relation as a whole:
//
//	order 4111: line numbers 1, 2  -> "line_number_unique" satisfied
//	order 4112: line numbers 1, 1  -> "line_number_unique" not-satisfied
const standardComponentDatabase = "tei_destination_order_e2e"

// standardComponentRule is the Rule both paths answer; the component's
// function names it, so the binding is part of the path that gives it its value.
const standardComponentRule = "sales.order.lines.line_number_unique"

// standardComponentWorkspace copies the reference Workspace and adds a standard
// business part whose item is bound to the Attribute that Rule reads.
func standardComponentWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	componentDir := filepath.Join(root, "standard-components")
	if err := os.MkdirAll(componentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	component := "component sales.quantity_check v1.0.0 {\n" +
		"    plugin sales.quantity_standard v1.0.0\n" +
		"    kind query\n" +
		"    item-group amount {\n" +
		"        item lineNumber type std.integer required\n" +
		"    }\n" +
		"    context application\n" +
		"    context database-alias\n" +
		"    function sales.check_quantity {\n" +
		"        intent query\n" +
		"        output amount\n" +
		"        context application\n" +
		"        validation " + standardComponentRule + "\n" +
		"    }\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(componentDir, "quantity-check.tei"), []byte(component), 0o644); err != nil {
		t.Fatal(err)
	}
	bindingDir := filepath.Join(root, "standard-bindings")
	if err := os.MkdirAll(bindingDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binding := "bind standard-component sales.quantity_check v1.0.0 {\n" +
		"    application order_entry\n" +
		"    item amount.lineNumber -> sales.order_line.line_number\n" +
		"    context database-alias \"sales\"\n" +
		"}\n"
	if err := os.WriteFile(filepath.Join(bindingDir, "order-entry.tei"), []byte(binding), 0o644); err != nil {
		t.Fatal(err)
	}
	// The two source roots have to be declared, or the declarations are not
	// read at all.
	manifestPath := filepath.Join(root, "tei.workspace.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(manifest), "  - environments\n",
		"  - environments\n  - standard-components\n  - standard-bindings\n", 1)
	if edited == string(manifest) {
		t.Fatalf("the reference manifest has no anchored environments source root")
	}
	if err := os.WriteFile(manifestPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// standardComponentFixture seeds the two orders on the disposable database and
// returns the shipped CLI.
func standardComponentFixture(t *testing.T) (binary, dsn string) {
	t.Helper()
	dsn = os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL standard-component agreement not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != standardComponentDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", standardComponentDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != standardComponentDatabase {
		t.Fatalf("expected %q, got %q: %v", standardComponentDatabase, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, order_id, line_number, item_code, quantity, unit_price) values
		(1, 4111, 1, 'A-100', 4, 10),
		(2, 4111, 2, 'B-200', 0, 10),
		(3, 4112, 1, 'A-100', 4, 10),
		(4, 4112, 1, 'B-200', 0, 10)`); err != nil {
		t.Fatalf("cannot seed the quantity rows: %v", err)
	}
	return buildCLIForLifecycle(t), dsn
}

// TestTheViewAndTheGeneratedApplicationAgreeOnAStandardComponentBoundRule is
// the combination the objective names: a Rule, the Query that reads it, and a
// standard business part that binds an item to the Attribute the Rule reads.
// The view and the generated application must agree on the answers, and the
// generator must report the standard function and that it carries the
// Validation the function names.
func TestTheViewAndTheGeneratedApplicationAgreeOnAStandardComponentBoundRule(t *testing.T) {
	cliBinary, dsn := standardComponentFixture(t)
	root := standardComponentWorkspace(t)
	if validated := runCLIProcessWithStreams(t, cliBinary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the standard component did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	// The generator's own statement first: it read the standard part, it does
	// not carry the function, and the Validation the function names is in this
	// application.
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{standardComponentRule},
		ReaderID: declarationReaderID,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	foundFunction := false
	for _, function := range app.StandardFunctions {
		if function.Function != "sales.check_quantity" {
			continue
		}
		foundFunction = true
		if function.Code != targetgen.StandardFunctionNotCarried {
			t.Fatalf("sales.check_quantity code=%q, want %q", function.Code, targetgen.StandardFunctionNotCarried)
		}
		for _, validation := range function.Validations {
			if validation.ID != standardComponentRule {
				continue
			}
			if !validation.Carried || validation.Code != targetgen.StandardValidationCarried {
				t.Fatalf("the function names %s as not carried, but this generation lowered it", validation.ID)
			}
		}
	}
	if !foundFunction {
		t.Fatalf("the generation does not report the standard function: %+v", app.StandardFunctions)
	}

	// The same rows through the product view. The expected answers are the
	// rule's meaning and the seed, not the other path's output.
	for _, tc := range []struct{ order, want string }{
		{"4111", "satisfied"},
		{"4112", "not-satisfied"},
	} {
		report, got := runRowScopedProductView(t, cliBinary, root, tc.order)
		if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
			t.Fatalf("view failed for order %s: code=%d stdout=%s stderr=%s", tc.order, got.code, got.stdout, got.stderr)
		}
		read := report.Result
		if read.Coverage != "complete" {
			t.Fatalf("order %s view coverage=%q, want complete", tc.order, read.Coverage)
		}
		if answer := read.PerRelation[standardComponentRule]; answer != tc.want {
			t.Fatalf("order %s view %s=%q, independently expected %q",
				tc.order, standardComponentRule, answer, tc.want)
		}
	}

	application := buildNoOverlapApplication(t, root, declarationReaderID, standardComponentRule)
	server := startGeneratedServer(t, application, dsn)
	defer server.stop()
	for _, tc := range []struct{ order, want string }{
		{"4111", "satisfied"},
		{"4112", "not-satisfied"},
	} {
		body := fetchRelationAnswers(t, server, tc.order)
		if body.Coverage != "complete" {
			t.Fatalf("order %s generated coverage=%q, want complete", tc.order, body.Coverage)
		}
		if answer := body.Answers[standardComponentRule]; answer != tc.want {
			t.Fatalf("order %s generated %s=%q, independently expected %q (answers=%v reasons=%v)",
				tc.order, standardComponentRule, answer, tc.want, body.Answers, body.Reasons)
		}
		if len(body.Reasons) != 0 {
			t.Fatalf("order %s decided answer carries reasons: %v", tc.order, body.Reasons)
		}
	}
}
