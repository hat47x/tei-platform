package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// This test measures the last `notAsked` condition the design record says has
// never been seen on a real database: a rule about **every row of a relation**.
//
// `plan/design/BROWSE_PATTERN_DATABASE_READ_GAP_2026-12.md` states that the
// real-database test checks only one of the three ways a rule is declined, and
// that a companion test has since measured the second ("about another
// relation"). This one reaches the third without touching any product code:
//
//   - the browse Pattern reads Data `sales.order`, so the synthetic relation a
//     browse read reports carries that Data's id (`sales.order`);
//   - a NEW relation-unique rule is declared over relation `sales.order` with
//     attribute `sales.order.order_id`, which IS an item of the rows read.
//
// So `ruleNotAskedReason` passes both of its conditions — the attribute belongs
// to these rows and the rule's relation equals the relation the read reports —
// and the rule reaches `detail.Decide`, which answers a relation-unique rule
// about the relation as a whole (`decisions.Relation`), never row by row. The
// read must decline it: reporting "the page holds no duplicate" as a decided
// answer would turn a page without a counterexample into "the relation
// satisfies the rule".
//
// The expectations are written from the model, not from the message:
//
//   - the new rule is not asked, and the reason says the rule speaks about
//     every row while the read returns the rows one Query selected;
//   - the read still answers the row rules for every row, which is what shows
//     it reached this Data instead of declining everything;
//   - the rows are still the Query's rows (a page), so the read is partial.
func TestABrowseReadDeclinesARuleAboutEveryRowOfARelation(t *testing.T) {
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

	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", root,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql",
	)
	if ddl.code != 0 {
		t.Fatalf("desired-schema failed: code=%d stdout=%s stderr=%s", ddl.code, ddl.stdout, ddl.stderr)
	}
	for _, table := range []string{"public.orders", "public.order_lines"} {
		if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
			t.Fatalf("cannot reset %s: %v", table, err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.orders", "public.order_lines"} {
			if _, err := db.Exec("drop table if exists " + table + " cascade"); err != nil {
				t.Errorf("cannot clean up %s: %v", table, err)
			}
		}
	})
	if _, err := db.Exec(ddl.stdout); err != nil {
		t.Fatalf("cannot apply the generated DDL: %v", err)
	}
	seedDir := filepath.Join("..", "..", "testdata", "destination-order-change")
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(seedDir, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the order-wide rule did not validate: %s%s", validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root,
		"-application", "order_entry",
		"-pattern", "order_entry.recent_orders",
		"-environment", "development",
		"-input", "from=2026-01-01T00:00:00Z",
		"-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	if strings.Contains(got.stdout, dsn) {
		t.Fatal("the database connection string appeared in the JSON output")
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Data     string                       `json:"data"`
			Coverage string                       `json:"coverage"`
			Rows     []json.RawMessage            `json:"rows"`
			PerRow   map[string]map[string]string `json:"perRow"`
			NotAsked map[string]string            `json:"notAsked"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}

	// The read is the seeded order list: three orders, still a page.
	if report.Result.Data != "sales.order" {
		t.Fatalf("data=%q, want sales.order: the Pattern reads the order list", report.Result.Data)
	}
	if len(report.Result.Rows) != 3 {
		t.Fatalf("rows=%d, want 3: the Seed has three orders", len(report.Result.Rows))
	}
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: a browse Query may restrict the rows", report.Result.Coverage)
	}

	// The order-wide rule is declined, naming the relation-wide shape of the
	// rule and the page shape of the read.
	const orderWideRule = "sales.order.order_id_unique"
	reason, declined := report.Result.NotAsked[orderWideRule]
	if !declined {
		t.Fatalf("%s is neither asked nor reported not asked: perRow=%v notAsked=%v",
			orderWideRule, report.Result.PerRow, report.Result.NotAsked)
	}
	if !strings.Contains(reason, "every row of a relation") {
		t.Fatalf("the reason does not say the rule is about every row: %q", reason)
	}
	if !strings.Contains(reason, "one Query selected") {
		t.Fatalf("the reason does not say the read returns a page: %q", reason)
	}
	for key, answers := range report.Result.PerRow {
		if _, answered := answers[orderWideRule]; answered {
			t.Fatalf("%s was answered for row %s although it is about every row of the relation", orderWideRule, key)
		}
	}

	// The row rules ARE asked for every row: the read reached this Data and
	// evaluated it, so the decline is about the rule's scope and not about a
	// failed read.
	for _, rule := range []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	} {
		if _, declined := report.Result.NotAsked[rule]; declined {
			t.Fatalf("%s was declined although it is about another Data and should be reported there: %q",
				rule, report.Result.NotAsked[rule])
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
// `sales.order` itself, so the scope check passes and the rule reaches the
// reader, which answers relation-unique rules about the relation as a whole.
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
