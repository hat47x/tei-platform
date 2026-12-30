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

// This test reads the detail rows of a real, disposable PostgreSQL database
// through the product CLI and asks a decision table over the same rows.
//
// The expected answers are hand-written from the Seed and from the table, not
// copied from the CLI output:
//
//	order 1001 lines: quantity 2, 0
//	order 1002 lines: quantity 1, 1
//
// and the decision answers `small` for a quantity below 10 and `large` from 10.
// Every seeded quantity is below 10, so every row answers `small`: the
// expectation follows from the Seed and the table alone.
//
// A missing DSN skips the test. A skip is not a pass, and the workflow that
// runs this file rejects a skip that names the DSN.
func TestDecisionTableAnswersRealPostgresRows(t *testing.T) {
	// The job that sets this DSN creates tei_browse_read_e2e and confirms it as
	// the disposable database, so this test asks for the same name. A test that
	// named a different database would refuse the environment it was given.
	const databaseName = "tei_browse_read_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; the decision real PostgreSQL read was not run")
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

	// The Workspace is the reference one, copied so a decision table can be
	// added beside its declarations without changing the shipped Workspace.
	workspaceRoot := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspaceRoot)
	writeDecisionTableSource(t, workspaceRoot)

	binary := buildCLIForLifecycle(t)
	ddl := runCLIProcessWithStreams(t, binary,
		"desired-schema", "-workspace", workspaceRoot,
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
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("cannot seed %s: %v", seed, err)
		}
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", workspaceRoot); validated.code != 0 {
		t.Fatalf("the Workspace with the decision table did not validate: %s%s", validated.stdout, validated.stderr)
	}

	// The seeded lines of each order, read off testdata/destination-order-change/seed.sql.
	// The key is order_line_id, which is the primary key the Workspace declares;
	// the value is the quantity the table reads.
	//
	//	order 1001: line 1 quantity 2, line 2 quantity 0, line 3 quantity 5
	//	order 1002: line 4 quantity 3, line 5 quantity 12
	//
	// The table answers `small` below 10 and `large` from 10, so every line but
	// order 1002's line 5 answers `small`, and that one answers `large`.
	wantQuantity := map[string]map[string]string{
		"1001": {"1": "2", "2": "0", "3": "5"},
		"1002": {"4": "3", "5": "12"},
	}

	var sawTable bool
	for order, quantities := range wantQuantity {
		report := readOrderLinesWithDecisions(t, binary, workspaceRoot, order)
		if got, want := report.Result.Coverage, "complete"; got != want {
			t.Fatalf("order %s: coverage = %q, want %q", order, got, want)
		}
		if len(report.Result.DecisionTables) != 1 {
			t.Fatalf("order %s: decision tables = %d, want the one the Workspace states", order, len(report.Result.DecisionTables))
		}
		table := report.Result.DecisionTables[0]
		if got, want := table.Operator, "sales.quantity_band"; got != want {
			t.Fatalf("order %s: applied decision = %q, want %q", order, got, want)
		}
		if len(table.Inputs) != 1 || table.Inputs[0].Name != "quantity" {
			t.Fatalf("order %s: applied decision inputs = %+v, want one input named quantity", order, table.Inputs)
		}
		sawTable = true
		for key, quantity := range quantities {
			answer, held := report.Result.DecisionPerRow[key]["sales.quantity_band"]
			if !held {
				t.Fatalf("order %s key %s: no decision answer", order, key)
				continue
			}
			// The expectation is written from the table and the Seed: every
			// seeded quantity is below 10, so the answer is `small`.
			// The expectation follows from the Seed and the table: below 10 the
			// first row answers `small`, from 10 the second row answers `large`.
			wantAnswer, wantRow := `"small"`, 1
			if quantity == "12" {
				wantAnswer, wantRow = `"large"`, 2
			}
			if got, want := answer.Outcome, "matched"; got != want {
				t.Fatalf("order %s key %s (quantity %s): outcome = %q, want %q", order, key, quantity, got, want)
			}
			if got, want := answer.Answer, wantAnswer; got != want {
				t.Fatalf("order %s key %s (quantity %s): answer = %q, want %q", order, key, quantity, got, want)
			}
			if answer.Row != wantRow {
				t.Fatalf("order %s key %s (quantity %s): row = %d, want %d", order, key, quantity, answer.Row, wantRow)
			}
		}
	}
	if !sawTable {
		t.Fatalf("the decision table was applied to no order; the test would check nothing")
	}
}

// decisionViewReport is the part of `tei view`'s JSON result this test reads.
type decisionViewReport struct {
	OK     bool `json:"ok"`
	Result struct {
		Coverage string `json:"coverage"`
		Rows     []struct {
			Key string `json:"key"`
		} `json:"rows"`
		PerRow         map[string]map[string]string `json:"perRow"`
		DecisionTables []struct {
			Operator  string `json:"operator"`
			File      string `json:"file"`
			HitPolicy string `json:"hitPolicy"`
			Inputs    []struct {
				Name        string   `json:"name"`
				Item        string   `json:"item"`
				DerivedFrom []string `json:"derivedFrom"`
			} `json:"inputs"`
		} `json:"decisionTables"`
		DecisionPerRow map[string]map[string]struct {
			Outcome string   `json:"outcome"`
			Row     int      `json:"row"`
			Answer  string   `json:"answer"`
			Rows    []int    `json:"rows"`
			Missing []string `json:"missing"`
			Unread  []string `json:"unread"`
			Derived []struct {
				Input     string `json:"input"`
				Value     string `json:"value"`
				Undecided string `json:"undecided"`
			} `json:"derived"`
		} `json:"decisionPerRow"`
		DecisionNotApplied []struct {
			Operator string `json:"operator"`
			File     string `json:"file"`
			Input    string `json:"input"`
			Reason   string `json:"reason"`
		} `json:"decisionNotApplied"`
	} `json:"result"`
}

func readOrderLinesWithDecisions(t *testing.T, binary, root, order string) decisionViewReport {
	t.Helper()
	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id="+order,
		"-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("order=%s: CLI failed: code=%d stdout=%s stderr=%s", order, got.code, got.stdout, got.stderr)
	}
	var report decisionViewReport
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("order=%s: cannot read the report: %v %s", order, err, got.stdout)
	}
	if !report.OK {
		t.Fatalf("order=%s: the report is not ok: %s", order, got.stdout)
	}
	return report
}

// writeDecisionTableSource adds a decision table and the operator it names to
// the copied Workspace. The table reads the quantity item the reference
// Workspace already declares, so the read that returns those rows has an item
// for every input.
func writeDecisionTableSource(t *testing.T, root string) {
	t.Helper()
	document := "# 数量の区分\n\n" +
		"```tei\n" +
		"namespace sales\n\n" +
		"operator sales.quantity_band:\n" +
		"  takes quantity: number\n" +
		"```\n\n" +
		"<!-- tei: decision of sales.quantity_band unique -->\n" +
		"| quantity | answer |\n" +
		"| --- | --- |\n" +
		"| 0 ..< 10 | \"small\" |\n" +
		"| 10 .. | \"large\" |\n"
	path := filepath.Join(root, "semantic", "sales", "quantity-band.tei.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readWorkspaceManifest(t, root), "tei.authoring/v1") {
		t.Fatalf("the copied Workspace does not select the authoring language that reads the table")
	}
}

// readWorkspaceManifest returns the manifest text, so the test can state that
// the table is read by a selected language instead of assuming it.
func readWorkspaceManifest(t *testing.T, root string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatalf("cannot read the Workspace manifest: %v", err)
	}
	return string(content)
}

var _ = sql.Open
