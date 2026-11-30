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

// Decision section 6 says the coverage qualification rests on the physical table
// holding what the persistence mapping declares: a same-named table with other
// columns is a different relation, and a read of it proves nothing about the
// relation the rules are answered for. The section recorded that assumption as
// unverified ("前者は確かめていない"). This test verifies it.
//
// The workspace declares a column the physical table does not have, and the
// Query does not read it, so the only thing that can notice is the physical
// check: without it the read would say `complete` about a table that is not the
// relation's.
const physicalColumnDatabase = "tei_destination_order_e2e"

// physicalColumnWorkspace copies the reference Workspace and states one more
// attribute of order_line, stored in a column the test's table does not create.
func physicalColumnWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const shipped = "    attribute shippedOn type std.date\n"
	if err := os.WriteFile(dataPath, []byte(replaceOnce(t, string(data), shipped,
		shipped+"    attribute note type std.text\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order-line.tei")
	article, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const primaryKey = "    primary-key sales.order_line.order_line_id\n"
	if err := os.WriteFile(persistencePath, []byte(replaceOnce(t, string(article), primaryKey,
		"    column sales.order_line.note -> note storage text optional\n"+primaryKey)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// A read whose physical table lacks a declared column is not called complete,
// and says which column is missing.
func TestACoverageClaimNeedsTheDeclaredColumnsInTheTable(t *testing.T) {
	dsn, _ := physicalColumnFixture(t)
	root := physicalColumnWorkspace(t)
	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace stating an extra stored column did not validate: %s%s", validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1001", "-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("the read failed: %s%s", got.stdout, got.stderr)
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage       string `json:"coverage"`
			CoverageReason string `json:"coverageReason"`
			Rows           []struct {
				Key string `json:"key"`
			} `json:"rows"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("the read did not succeed: %s", got.stdout)
	}
	// The Query itself is a plain read of one table by its parent column, so
	// without the physical column check this read would be called complete.
	if report.Result.Coverage == "complete" {
		t.Fatalf("a table missing a declared column was called complete: %s", got.stdout)
	}
	if !strings.Contains(report.Result.CoverageReason, "note") {
		t.Fatalf("the partial reason does not name the missing column: %q", report.Result.CoverageReason)
	}
	// The rows are still read; only the claim about the relation is withheld.
	if len(report.Result.Rows) == 0 {
		t.Fatalf("the read returned no row, so the check stopped the read instead of the claim: %s", got.stdout)
	}
}

// physicalColumnFixture seeds the reference rows and creates the table without
// the column the Workspace declares.
func physicalColumnFixture(t *testing.T) (string, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL physical column check not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != physicalColumnDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", physicalColumnDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != physicalColumnDatabase {
		t.Fatalf("expected %q, got %q: %v", physicalColumnDatabase, actual, err)
	}
	// The shared shape has the columns the reference persistence declares; the
	// Workspace in this test declares one more, which this table deliberately
	// does not hold.
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, '2026-03-31'),
			(2, 1001, 2, 'B-200', 0, 250, '2026-04-01')
	`); err != nil {
		t.Fatalf("cannot seed the rows: %v", err)
	}
	return dsn, db
}
