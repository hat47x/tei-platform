package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test fixes, on a real disposable PostgreSQL, that a rule about **every
// row of a relation** cannot be made to reach a browse read's `notAsked` list
// by naming the synthetic relation a browse read reports.
//
// The design record (`plan/design/BROWSE_PATTERN_DATABASE_READ_GAP_2026-12.md`)
// left one of the three `notAsked` conditions measured only from the code. The
// companion tests measured the other two on real rows. This one closes the last
// shape from the refusal side:
//
// The natural shape — a browse Pattern over Data `sales.order`, with a
// relation-unique rule whose Relation is the relation the browse read reports
// (`browseRelation` reports the Data's own id) — is **refused at accept time**:
//
//   - `UNKNOWN_SEMANTIC_VALIDATION_RELATION`: `sales.order` is not a relation
//     of the semantic model. A relation's id is the parent Data's id plus the
//     relation name (`sales.order.lines`), so the synthetic id a browse read
//     reports is never a relation a rule can name;
//   - `HEADER_DETAIL_BINDING_RULE_OTHER_RELATION`: a rule whose relation no
//     header-detail binding reads is refused when the Application is accepted,
//     independently of what a browse read would do with it.
//
// The test states both diagnostics as its expectation. If the accept rules
// ever change so that this shape is accepted, the test fails and names the
// change: that would be the moment to write the real-database measurement of
// the "every row of a relation" condition instead of this refusal record.
//
// A skip is not a pass: the workflow rejects a skip that names the DSN.
func TestARelationWideRuleOverTheSyntheticBrowseRelationIsRefusedAtAccept(t *testing.T) {
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the browse real PostgreSQL read was not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify a database without explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actualName string
	if err := db.QueryRow("select current_database()").Scan(&actualName); err != nil || actualName != databaseName {
		t.Fatalf("isolated PostgreSQL database check failed: actual=%q err=%v", actualName, err)
	}

	root := browseOrderWorkspaceWithRelationUniqueRule(t)
	binary := buildCLIForLifecycle(t)

	// The acceptance check is what refuses the shape, so the measurement is the
	// refusal itself: `desired-schema` must fail, naming both diagnostics.
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", root,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code == 0 {
		t.Fatalf("the Workspace whose relation-unique rule names the synthetic relation was accepted; the accept rules changed, so the real-database measurement of the 'every row of a relation' condition has to be written instead of this refusal record:\n%s", ddl.stdout)
	}
	for _, diagnostic := range []string{
		"UNKNOWN_SEMANTIC_VALIDATION_RELATION",
		"HEADER_DETAIL_BINDING_RULE_OTHER_RELATION",
	} {
		if !strings.Contains(ddl.stdout+ddl.stderr, diagnostic) {
			t.Fatalf("the refusal does not name %s; the shape was refused for another reason and this record is stale:\n%s%s",
				diagnostic, ddl.stdout, ddl.stderr)
		}
	}
}

// browseOrderWorkspaceWithRelationUniqueRule copies the reference Workspace and
// declares one new relation-unique rule over relation `sales.order`, then uses
// it from the Application.
//
// The existing order-wide rule names relation `sales.order.lines`, which a
// browse read of Data `sales.order` reports as a *different* relation; that
// shape is the companion test's measurement. This one names relation
// `sales.order` itself — the id a browse read of `sales.order` reports — so the
// scope check would pass and the rule would reach the reader, which answers
// relation-unique rules about the relation as a whole. The accept rules refuse
// the shape before any read happens.
func browseOrderWorkspaceWithRelationUniqueRule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// A new rule over relation `sales.order` with an attribute of that Data.
	validationPath := filepath.Join(root, "semantic", "sales", "validation.tei")
	validation, err := os.ReadFile(validationPath)
	if err != nil {
		t.Fatal(err)
	}
	const ruleDecl = "validation sales.order_line.line_number_positive positive {\n" +
		"    attribute sales.order_line.line_number\n}\n"
	if strings.Count(string(validation), ruleDecl) != 1 {
		t.Fatalf("unexpected validation document: %s", validation)
	}
	const newRule = "validation sales.order.order_id_unique relation-unique {\n" +
		"    relation sales.order\n" +
		"    attribute sales.order.order_id\n}\n"
	edited := strings.Replace(string(validation), ruleDecl, ruleDecl+"\n"+newRule, 1)
	if err := os.WriteFile(validationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	// The Application uses it, so the read sees it among its rules.
	applicationPath := filepath.Join(root, "applications", "order-entry", "application.tei")
	application, err := os.ReadFile(applicationPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(application), anchor) != 1 {
		t.Fatalf("unexpected application document: %s", application)
	}
	edited = strings.Replace(string(application), anchor, anchor+"    uses validation sales.order.order_id_unique\n", 1)
	if err := os.WriteFile(applicationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
