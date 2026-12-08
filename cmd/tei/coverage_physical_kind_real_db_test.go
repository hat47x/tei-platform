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

// Decision section 6 says a coverage claim rests on the read's physical source
// being the relation's own table: a plain table, with no row-level security and
// no inherited rows, holding the columns the persistence mapping declares.
// PostgresPhysicalReadAllowsComplete checks all four in the same read-only
// transaction that ran the Query.
//
// Three of the four are pinned against a real PostgreSQL: the declared columns
// (coverage_declared_columns_real_db_test.go) and row-level security
// (destination_order_runtime_pg_test.go). The physical *kind* was not: nothing
// created a view or a table with inherited rows and asked what the read answers.
// This test does, because the refusal is what keeps `coverage: complete` from
// being claimed about a source that can hold rows the Query did not select.
//
// The expectations are written from the guarantee, not from the current reason
// strings: a view could add rows the Query's WHERE does not restrict, and a
// parent table with a child inheriting from it can return a child's rows through
// that parent's Query. Both therefore must stop the claim; what the message says
// is checked only far enough to name the physical source as the cause.

const physicalKindDatabase = "tei_destination_order_e2e"

// readCoverageForOrder runs the product CLI over a copied reference Workspace
// against the isolated database and returns the coverage claim and reason.
func readCoverageForOrder(t *testing.T, root, orderID string) (coverage, reason string) {
	t.Helper()
	binary := buildCLIForLifecycle(t)
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id="+orderID, "-format", "json",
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
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if len(report.Result.Rows) == 0 {
		t.Fatalf("the read returned no row, so the check stopped the read instead of the claim: %s", got.stdout)
	}
	return report.Result.Coverage, report.Result.CoverageReason
}

// physicalKindFixture opens the isolated database, seeds the reference rows and
// owns the physical kind of `public.order_lines` for one test.
func physicalKindFixture(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL physical kind check not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != physicalKindDatabase {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", physicalKindDatabase)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != physicalKindDatabase {
		t.Fatalf("expected %q, got %q: %v", physicalKindDatabase, actual, err)
	}
	// The shared helper drops both the table and any child table it created.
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
	return db
}

// A read of a plain table is called complete: the qualification must not refuse
// everything, or the refusals below would prove nothing.
func TestAPlainTableCanBeCalledComplete(t *testing.T) {
	physicalKindFixture(t)
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	if coverage, reason := readCoverageForOrder(t, root, "1001"); coverage != "complete" {
		t.Fatalf("a plain table was not called complete: coverage=%q reason=%q", coverage, reason)
	}
}

// A view is not the relation's table. The Query reads `public.order_lines`; were
// that name to resolve to a view, its rows would be whatever the view computes,
// so a read of it cannot be called the relation's complete read.
func TestACoverageClaimIsWithheldForAView(t *testing.T) {
	db := physicalKindFixture(t)
	// Replace the table with a view of the same name over a copy of the rows, so
	// the Query still runs and still returns rows -- only the source's kind
	// changes.
	if _, err := db.Exec("alter table public.order_lines rename to order_lines_rows"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("create view public.order_lines as select * from public.order_lines_rows"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			"drop view if exists public.order_lines",
			"drop table if exists public.order_lines_rows",
		} {
			if _, err := db.Exec(statement); err != nil {
				t.Errorf("cannot clean up the isolated view probe: %v", err)
			}
		}
	})

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	coverage, reason := readCoverageForOrder(t, root, "1001")
	if coverage == "complete" {
		t.Fatalf("a view was called the relation's complete read: reason=%q", reason)
	}
	// The reason has to send the reader to the physical source rather than to
	// the Query or an unrelated cause.
	for _, want := range []string{"source", "table"} {
		if !strings.Contains(reason, want) {
			t.Errorf("the partial reason does not name %q: %q", want, reason)
		}
	}
}

// A table that has children attached through inheritance can return a child's
// rows through the parent's Query, so a read of the parent alone is not the
// relation's complete read.
func TestACoverageClaimIsWithheldForATableWithInheritedRows(t *testing.T) {
	db := physicalKindFixture(t)
	if _, err := db.Exec("create table public.order_lines_child () inherits (public.order_lines)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		insert into public.order_lines_child
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values (3, 1001, 3, 'C-300', 5, 0, null)
	`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec("drop table if exists public.order_lines_child"); err != nil {
			t.Errorf("cannot clean up the isolated inheritance probe: %v", err)
		}
	})

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	coverage, reason := readCoverageForOrder(t, root, "1001")
	if coverage == "complete" {
		t.Fatalf("a table with inherited rows was called the relation's complete read: reason=%q", reason)
	}
	for _, want := range []string{"source", "table"} {
		if !strings.Contains(reason, want) {
			t.Errorf("the partial reason does not name %q: %q", want, reason)
		}
	}
}
