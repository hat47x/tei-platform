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

// This test measures the one `notAsked` condition the design record says has
// never been seen on a real database.
//
// `plan/design/BROWSE_PATTERN_DATABASE_READ_GAP_2026-12.md` states that the
// real-database test checks only one of the three ways a rule is declined
// ("the rule is about <attribute>, which is not an item of <Data>"), and that
// the other two — a rule about a *different relation*, and a rule about every
// row of a relation — were only read from the code.
//
// The shape below reaches the "different relation" one without touching any
// product code:
//
//   - the browse Pattern reads Data `sales.order_line`, so the synthetic
//     relation a browse read reports carries that Data's id;
//   - the Application's rule `sales.order.lines.line_number_unique` is declared
//     over relation `sales.order.lines` but names attribute
//     `sales.order_line.line_number`, which *is* an item of the rows read.
//
// So the first condition cannot apply (the attribute belongs to these rows)
// and the second one is the only one left. The expectations are written from
// the model, not from the message:
//
//   - the rule is not asked, because it is about another relation;
//   - the two rules whose attributes are items of these rows and name no
//     relation ARE asked for each row, which is what shows the read evaluated
//     this Data rather than declining everything.
func TestABrowseReadDeclinesARuleAboutAnotherRelation(t *testing.T) {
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

	root := browseLineWorkspace(t)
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
		t.Fatalf("the Workspace carrying the line list did not validate: %s%s", validated.stdout, validated.stderr)
	}

	const patternID = "order_entry.order_lines_browse"
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root,
		"-application", "order_entry",
		"-pattern", patternID,
		"-environment", "development",
		"-input", "order_id=1001",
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

	// The read is of the orders' lines: three seeded lines of order 1001, and
	// a browse read never claims the relation's every row.
	if report.Result.Data != "sales.order_line" {
		t.Fatalf("data=%q, want sales.order_line: the Pattern reads a line list", report.Result.Data)
	}
	if len(report.Result.Rows) != 3 {
		t.Fatalf("rows=%d, want 3: order 1001 has three seeded lines", len(report.Result.Rows))
	}
	if report.Result.Coverage != "partial" {
		t.Fatalf("coverage=%q, want partial: a browse Query may restrict the rows", report.Result.Coverage)
	}

	// The rule about another relation is declined, naming the relation from the
	// model and the relation this read reports.
	const otherRelationRule = "sales.order.lines.line_number_unique"
	reason, declined := report.Result.NotAsked[otherRelationRule]
	if !declined {
		t.Fatalf("%s is neither asked nor reported not asked: perRow=%v notAsked=%v",
			otherRelationRule, report.Result.PerRow, report.Result.NotAsked)
	}
	if !strings.Contains(reason, "sales.order.lines") {
		t.Fatalf("the reason does not name the rule's relation sales.order.lines: %q", reason)
	}
	if !strings.Contains(reason, "sales.order_line") {
		t.Fatalf("the reason does not name the Data this read returned: %q", reason)
	}
	// Declining is not the same as answering: a page of rows must not be read
	// as an answer about the relation.
	for key, answers := range report.Result.PerRow {
		if _, answered := answers[otherRelationRule]; answered {
			t.Fatalf("%s was answered for row %s although it is about another relation", otherRelationRule, key)
		}
	}

	// The two rules that speak about these rows and name no relation ARE asked:
	// this is what shows the read reached this Data instead of declining
	// everything.
	for _, rule := range []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	} {
		if _, declined := report.Result.NotAsked[rule]; declined {
			t.Fatalf("%s speaks about these rows and names no relation, so it must be asked: %q",
				rule, report.Result.NotAsked[rule])
		}
		answered := 0
		for _, answers := range report.Result.PerRow {
			if _, present := answers[rule]; present {
				answered++
			}
		}
		if answered != len(report.Result.PerRow) {
			t.Fatalf("%s was answered for %d of %d rows", rule, answered, len(report.Result.PerRow))
		}
	}
}

// browseLineWorkspace copies the reference Workspace and adds a browse Pattern
// over Data `sales.order_line` with the Query it names.
//
// Neither file touches an existing declaration: the reference Workspace only
// has a header-detail Pattern over the lines, so a line *list* read is added
// beside it.
func browseLineWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	files := map[string]string{
		"applications/order-entry/queries/order_lines_browse.tei": "query order_entry.order_lines_browse {\n" +
			"    input order_id sales.order_id\n" +
			"    datasource sales\n" +
			"    sql postgres file \"order_lines_browse.sql\"\n" +
			"    result {\n" +
			"        column order_line_id -> sales.order_line.order_line_id\n" +
			"        column line_number -> sales.order_line.line_number\n" +
			"        column item_code -> sales.order_line.item_code\n" +
			"        column quantity -> sales.order_line.quantity\n" +
			"        column unit_price -> sales.order_line.unit_price\n" +
			"    }\n}\n",
		"applications/order-entry/queries/order_lines_browse.sql": "SELECT\n" +
			"  ol.order_line_id, ol.line_number, ol.item_code, ol.quantity, ol.unit_price\n" +
			"FROM public.order_lines AS ol\n" +
			"WHERE ol.order_id = :order_id\n" +
			"ORDER BY ol.line_number\n",
		"applications/order-entry/patterns/order-lines-browse.tei": "pattern order_entry.order_lines_browse browse {\n" +
			"    data sales.order_line\n" +
			"    query order_entry.order_lines_browse\n}\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
