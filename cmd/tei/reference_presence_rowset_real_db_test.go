package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5: the reference Workspace declares typed predicates and the
// example tables that state their meaning, and `tei validate` compares the two.
// The acceptance this test adds is narrower than the table's: the predicate has
// to decide a real PostgreSQL row, and the row-set form has to decide the
// relation the rule reads through.
//
// #6592 fixed the same claim for `code_non_empty` and `code_differs` (the
// `text` and `any` predicates, one row at a time). Two shapes were left:
//
//   - `presence` read from a nullable column. The reference maps
//     `sales.order_line.shipped_on` from a `date` column declared `optional`, so
//     a row whose day is NULL is a row that holds no value — which is exactly
//     what `sales.line_is_absent` states. This is not a boolean attribute, so
//     the earlier test's reason for skipping `presence` ("the reference carries
//     no nullable-only attribute") does not hold for this column.
//   - the row-set form (`sales.code_non_empty_rows`, `sales.line_is_absent_rows`).
//     The earlier test reads only one row per rule, so `refutes on some rows` was
//     never exercised against real rows.
//
// Nothing about the reference changes here. The copy names the reference's own
// operators inside rules, because a declaration becomes an answer through a rule.
func TestTheReferencePresenceAndRowSetPredicatesDecideRealPostgres(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)
	// Order 1001's three rows get three different shipped days so that each
	// answer can be told apart: one day, another day, and no day at all.
	if _, err := db.Exec(`
		update public.order_lines set shipped_on = '2026-04-01' where order_line_id = 1
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		update public.order_lines set shipped_on = '2026-05-01' where order_line_id = 2
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		update public.order_lines set shipped_on = null where order_line_id = 3
	`); err != nil {
		t.Fatal(err)
	}
	// The seed is part of the expectation, so state what it holds rather than
	// assume the updates landed.
	for _, want := range []struct {
		key   int
		holds bool
	}{{1, true}, {2, true}, {3, false}} {
		var holds bool
		if err := db.QueryRow(`select shipped_on is not null from public.order_lines where order_line_id = $1`, want.key).Scan(&holds); err != nil {
			t.Fatal(err)
		}
		if holds != want.holds {
			t.Fatalf("row %d holds a day=%v, want %v", want.key, holds, want.holds)
		}
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	rules := "# Rules over the reference's declared predicates, presence and row-set forms\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order_line.ship_day_absent:\n" +
		"  sales.order_line.shipped_on is sales.line_is_absent\n\n" +
		"rule sales.order.lines.every_ship_day_absent:\n" +
		"  sales.order_line.shipped_on is sales.line_is_absent_rows per sales.order.lines\n" +
		"```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-presence-rules.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	edited := replaceOnce(t, string(app), anchor,
		anchor+"    uses validation sales.order_line.ship_day_absent\n"+
			"    uses validation sales.order.lines.every_ship_day_absent\n")
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("the reference's own declarations do not validate with a presence rule over them: %s%s", check.stdout, check.stderr)
	}

	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool `json:"ok"`
		Result struct {
			PerRow      map[string]map[string]string `json:"perRow"`
			PerRelation map[string]string            `json:"perRelation"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view: %v %s%s", err, got.stdout, got.stderr)
	}

	// Written by hand from the seed, not read from the run:
	//   key 1 holds a shipped day → the row holds a value
	//   key 2 holds a shipped day → the row holds a value
	//   key 3 holds nothing       → the row holds no value
	const (
		rowRule      = "sales.order_line.ship_day_absent"
		relationRule = "sales.order.lines.every_ship_day_absent"
	)
	for _, expected := range []struct {
		key, want string
	}{
		{"1", "not-satisfied"},
		{"2", "not-satisfied"},
		{"3", "satisfied"},
	} {
		if answer := report.Result.PerRow[expected.key][rowRule]; answer != expected.want {
			t.Fatalf("row %s %s=%q, want %q (the seed's shipped_on decides it)", expected.key, rowRule, answer, expected.want)
		}
	}
	// `refutes on some rows`: two rows hold a day, so the relation-wide form is
	// refuted. A predicate that read only the rows it liked would answer
	// satisfied here, which is what this line fixes.
	if answer := report.Result.PerRelation[relationRule]; answer != "not-satisfied" {
		t.Fatalf("%s=%q, want not-satisfied: two rows hold a shipped day", relationRule, answer)
	}
}
