package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// plan/NOW.md, road 5: the road is completed as a LIST — which type's predicates
// are decided from real PostgreSQL rows.
//
// The reference Workspace declares eight typed predicates. On main:
//
//	text      decided from real rows (reference_predicate_real_db_test.go)
//	any       decided from real rows (reference_predicate_real_db_test.go)
//	presence  decided from real rows (reference_presence_rowset_real_db_test.go)
//	truth     NOT decided from real rows — this test closes it
//
// `truth` is the one that was left out. `reference_predicate_examples_test.go`
// compares `sales.settled_is_false`'s example table with `tei.truth.is-false`,
// which is a table-to-implementation comparison: it says the table and the
// implementation agree, not that a row's answer is right. The reference has no
// boolean attribute to decide the operator from, so no rule over it can exist
// until one is added.
//
// This test adds the value the reference lacks — a boolean `settled` on
// `sales.order_line`, mapped to the seed's `settled` column — and asks the
// reference's OWN operator to answer it per row. The seed states three values
// by hand: true, false, NULL. The expectations below are written from those
// values, not from the implementation's output.
func TestTheReferenceTruthPredicateDecidesRealPostgresRows(t *testing.T) {
	db, dsn := seedTruthAnyOrderLines(t)

	// The seed states settled = true / false / NULL. Read them back so an
	// expectation below is anchored to the rows rather than to what this test
	// hopes the seed says.
	for row, want := range map[int]sql.NullBool{
		1: {Bool: true, Valid: true},
		2: {Bool: false, Valid: true},
		3: {},
	} {
		var got sql.NullBool
		if err := db.QueryRow(`select settled from public.order_lines where order_line_id=$1`, row).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("row %d settled=%+v, want %+v: the seed changed, so the expectations below are stale", row, got, want)
		}
	}

	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	// The boolean attribute and its mapping, which the reference does not
	// declare. Only the value is added here; the operator stays the reference's.
	installOrderLinePersistenceColumns(t, root, [2]string{"settled", "sales.order_line.settled"})
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute unitPrice type std.money\n"
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute settled type std.boolean\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	installOrderLineResultColumns(t, root, [2]string{"settled", "sales.order_line.settled"})

	rules := "# A rule over the reference's declared truth predicate\n\n```tei\nnamespace sales\n\n" +
		"rule sales.order_line.settled_is_false:\n  sales.order_line.settled is sales.settled_is_false\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-predicate-rules.tei.md"), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}

	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	app, err := os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	editedApp := replaceOnce(t, string(app), anchor,
		anchor+"    uses validation sales.order_line.settled_is_false\n")
	if err := os.WriteFile(application, []byte(editedApp), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := buildCLIForLifecycle(t)
	if check := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); check.code != 0 {
		t.Fatalf("the reference's own declaration does not validate with a rule over it: %s%s", check.stdout, check.stderr)
	}

	t.Setenv("TEI_VIEW_PG_DSN", dsn)
	got := runCLIProcessWithStreams(t, binary, "view", "-workspace", root,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-environment", "development", "-input", "order_id=1001", "-format", "json")
	var report struct {
		OK     bool
		Result struct {
			PerRow map[string]map[string]string
		}
	}
	if err := json.Unmarshal([]byte(got.stdout), &report); err != nil || got.code != 0 || !report.OK {
		t.Fatalf("view: %v %s%s", err, got.stdout, got.stderr)
	}

	const yes, no, undecided = "satisfied", "not-satisfied", "undecided"
	// Rows: key 1 settled=true, key 2 settled=false, key 3 settled=NULL.
	// is-false: true -> not-satisfied, false -> satisfied, NULL -> undecided
	// (a value is not there, so "is it false?" has no answer).
	for i, want := range [3]string{no, yes, undecided} {
		key := fmt.Sprint(i + 1)
		if answer := report.Result.PerRow[key]["sales.order_line.settled_is_false"]; answer != want {
			t.Errorf("row %s sales.order_line.settled_is_false=%q, want %q", key, answer, want)
		}
	}
}
