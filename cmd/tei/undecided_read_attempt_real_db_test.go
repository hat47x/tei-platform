package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file measures the other half of `read-attempt-unknown`: the view path
// must NOT report it.
//
// The reason fires when a rule reads more than one of its inputs from data and
// the reader cannot say those values came from one Read Attempt. The scenario
// path cannot say it (a Validation Fixture is a bag of named values), so
// TestScenarioCannotStateAReadAttemptAndStaysUndecided measures that path
// reporting the reason.
//
// The view path reads one Contract Query execution. One execution is one
// attempt by construction, so the same rule over the same shape of values must
// be decided rather than left undecided. The test below uses the rule the
// scenario test uses — the subject and `high:` both come from data — so the
// condition that would make the reason fire is present, and the answer being
// decided is what shows the attempt was stated.
//
// A test that merely asserted the string is absent would pass even if the rule
// had never been evaluated; this one first requires a real per-row answer.

// withinRuleIDRealDB is the rule both this file and the scenario test declare.
const withinRuleIDRealDB = "sales.order_line.quantity_within_price"

// realDBWithinWorkspace copies the reference Workspace and declares the
// multi-input rule whose subject and upper bound both come from the row.
func realDBWithinWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"),
		"languages:\n  - tei.authoring/v1\nimplementations:\n  - operator: sales.within\n    use: tei.number.within\n")
	ruleDoc := "```tei\nnamespace sales\n\noperator sales.within:\n" +
		"  takes value: number\n  takes low: number\n  takes high: number\n\n" +
		"rule " + withinRuleIDRealDB + ":\n" +
		"  sales.order_line.quantity is sales.within low: 0 high: sales.order_line.unit_price\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "quantity-within-price.tei.md"),
		[]byte(ruleDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	appContent, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(appContent), anchor,
		anchor+"    uses validation "+withinRuleIDRealDB+"\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheViewPathStatesAReadAttemptAndDecidesTheMultiInputRule fixes that the
// real-database path never reports `read-attempt-unknown` for the very rule
// whose two data inputs would trigger it if the attempt were unstated.
func TestTheViewPathStatesAReadAttemptAndDecidesTheMultiInputRule(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to modify the database without the disposable-database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}
	createOrderLinesTable(t, db, orderLinesTableSpec{})
	seed, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", "seed.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(seed)); err != nil {
		t.Fatal(err)
	}

	root := realDBWithinWorkspace(t)
	binary := buildCLIForLifecycle(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace declaring the multi-input rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	t.Setenv("TEI_VIEW_PG_DSN", dsn)

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1001", "-format", "json",
	)
	if got.code != 0 {
		t.Fatalf("view failed: %s%s", got.stdout, got.stderr)
	}
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			PerRow map[string]map[string]string `json:"perRow"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || !report.OK {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}

	// Independently written from the seed: order 1001 has three lines and only
	// the third holds a quantity above its unit price (5 against 0).
	const ruleAnswer = "sales.order_line.quantity_within_price"
	want := map[string]string{"1": "satisfied", "2": "satisfied", "3": "not-satisfied"}
	if len(report.Result.PerRow) != len(want) {
		t.Fatalf("rows=%d, want %d: %+v", len(report.Result.PerRow), len(want), report.Result.PerRow)
	}
	for key, expected := range want {
		row, ok := report.Result.PerRow[key]
		if !ok {
			t.Fatalf("row %s is absent from perRow: %+v", key, report.Result.PerRow)
		}
		if answer := row[ruleAnswer]; answer != expected {
			t.Fatalf("row %s: %s=%q, want %q", key, ruleAnswer, answer, expected)
		}
	}

	// The rule was decided rather than left undecided, and the reason that would
	// have stopped it does not appear anywhere in the report.
	if strings.Contains(got.stdout, "read-attempt-unknown") {
		t.Fatalf("the view path reported read-attempt-unknown for a rule it read in one execution:\n%s", got.stdout)
	}
}
