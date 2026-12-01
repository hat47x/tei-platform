//go:build !tei_order_only && !tei_repair_only

package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// `plan/NOW.md` names the next product change: pin, through the real-DB path,
// that the typed predicates' examples are matched by the implementations, and
// close the rest of road item 5.
//
// The reference Workspace declares the typed predicates and, beside each, the
// example table that states what it means (`semantic/sales/predicates.tei.md`),
// so `tei validate` already checks the examples against the selected
// implementations. What was missing is a rule over those reference operators
// decided on rows PostgreSQL actually returned: the examples are checked at
// validation time, and nothing yet showed the same predicates answering through
// `tei view -environment`.
//
// This test adds only rules. It declares no operator and selects no
// implementation, because the reference Workspace already does both: a second
// declaration would be a duplicate. The expectations are written from the seed,
// not from the run.
func TestTheReferenceTypedPredicatesDecideRealPostgresRows(t *testing.T) {
	const databaseName = "tei_destination_order_e2e"
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read of the reference typed predicates not run")
	}
	if os.Getenv("TEI_VIEW_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", databaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("expected %q, got %q: %v", databaseName, actual, err)
	}

	createOrderLinesTable(t, db, orderLinesTableSpec{})
	// Order 1001's three rows hold codes A-100, B-200 and no code at all. The
	// third row is what separates "a text is not empty" from "the row holds no
	// text": the predicate is not satisfied there, and the relation that reads
	// every row is not-satisfied because of it.
	if _, err := db.Exec(`
		insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price, shipped_on)
		values
			(1, 1001, 1, 'A-100', 2, 100, NULL),
			(2, 1001, 2, 'B-200', 0, 250, NULL),
			(3, 1001, 3, '',      5,   0, NULL)
	`); err != nil {
		t.Fatalf("cannot seed the order lines: %v", err)
	}
	var emptyCodes int
	if err := db.QueryRow(`select count(*) from public.order_lines where item_code = ''`).Scan(&emptyCodes); err != nil || emptyCodes != 1 {
		t.Fatalf("the seed should hold one row with no code: count=%d err=%v", emptyCodes, err)
	}

	binary := buildCLIForLifecycle(t)
	root := referenceTypedPredicateWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the rules over the reference predicates did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	got := runCLIProcessWithStreams(t, binary,
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_lines", "-environment", "development",
		"-input", "order_id=1001", "-format", "json",
	)
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			Coverage    string                       `json:"coverage"`
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil {
		t.Fatalf("cannot read the report: %v\n%s", err, got.stdout)
	}
	if got.code != 0 || !report.OK {
		code := ""
		if report.Error != nil {
			code = report.Error.Code + ": " + report.Error.Message
		}
		t.Fatalf("the read over the reference predicates failed: code=%d %s\n%s", got.code, code, got.stdout)
	}

	// The seed decides the expectation: A-100 and B-200 are texts that hold
	// something, the empty text holds nothing, and no row holds a shipped day
	// so every row reads the absence as a value it does not hold.
	const (
		codeRule  = codeNonEmptyRuleID
		everyRule = everyCodeNonEmptyRuleID
		dayRule   = shipDayAbsentRuleID
	)
	for key, want := range map[string]string{"1": "satisfied", "2": "satisfied", "3": "not-satisfied"} {
		if answer := report.Result.PerRow[key][codeRule]; answer != want {
			t.Fatalf("row %s %s=%q, want %q (the seed's item_code decides it)", key, codeRule, answer, want)
		}
	}
	// One row holds no text, so the relation-wide predicate is refuted.
	if answer := report.Result.PerRelation[everyRule]; answer != "not-satisfied" {
		t.Fatalf("%s=%q, want not-satisfied: one row holds no code", everyRule, answer)
	}
	// Every row holds no shipped day, so `presence.is-absent` is satisfied on
	// each of them. A row nobody read would be undecided instead; the read is
	// complete here, so a satisfied answer proves the column was read.
	for key := range map[string]bool{"1": true, "2": true, "3": true} {
		if answer := report.Result.PerRow[key][dayRule]; answer != "satisfied" {
			t.Fatalf("row %s %s=%q, want satisfied: the row holds no day", key, dayRule, answer)
		}
	}
}

// referenceTypedPredicateWorkspace copies the reference Workspace and adds the
// rules over its own typed predicates. It declares no operator and selects no
// implementation: the reference source states both, and repeating either would
// be a duplicate that the load refuses.
func referenceTypedPredicateWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	rulePath := filepath.Join(root, "semantic", "sales", "zz-reference-predicates.tei.md")
	if err := os.WriteFile(rulePath, []byte(
		"# 参照Workspaceの型付き述語を規則から使う\n\n```tei\nnamespace sales\n\n"+
			"rule "+codeNonEmptyRuleID+":\n  sales.order_line.item_code is sales.code_non_empty\n\n"+
			"rule "+everyCodeNonEmptyRuleID+":\n  sales.order_line.item_code is sales.code_non_empty_rows per sales.order.lines\n\n"+
			"rule "+shipDayAbsentRuleID+":\n  sales.order_line.shipped_on is sales.line_is_absent\n```\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	uses := "    uses validation " + codeNonEmptyRuleID + "\n" +
		"    uses validation " + everyCodeNonEmptyRuleID + "\n" +
		"    uses validation " + shipDayAbsentRuleID + "\n"
	edited := replaceOnce(t, string(content), anchor, anchor+uses)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The three rules this test adds, named once so the document and the
// expectations cannot drift apart.
const (
	codeNonEmptyRuleID      = "sales.order_line.code_non_empty"
	everyCodeNonEmptyRuleID = "sales.order.lines.every_code_non_empty"
	shipDayAbsentRuleID     = "sales.order_line.ship_day_absent"
)
