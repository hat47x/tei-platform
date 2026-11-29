package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `plan/NOW.md` road item 5's next product change: the assignment of an
// operator's inputs is read through the evaluation path (validationeval.Decide)
// and answered for rows that came from PostgreSQL.
//
// The existing real-DB tests declare the operator and the rule in the SAME
// document, so a path that dropped the carried assignment would still answer
// them: the local declaration index would supply the input names. This test
// splits them. The operator is declared in one document and the rules in
// another, so the only way the answer can be produced is the assignment that
// crossed the source boundary.
//
// The seeded rows of order 1001 and 1002 and the rule's own range 0..5:
//
//	order 1001: quantities 2, 0, 5   -> every row within 0..5   satisfied
//	order 1002: quantities 3, 12     -> 12 is above the high    not-satisfied
//
// The expected answers are written from those rows.
const crossSourceDatabase = "tei_destination_order_e2e"

const crossSourceOperatorDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"operator sales.between:\n" +
	"  takes value: number\n" +
	"  takes low: number\n" +
	"  takes high: number\n" +
	"```\n"

const crossSourceRuleDocument = "```tei\n" +
	"namespace sales\n" +
	"\n" +
	"rule sales.order_line.quantity_in_range:\n" +
	"  sales.order_line.quantity is sales.between low: 0 high: 5\n" +
	"```\n"

// crossSourceWorkspace copies the reference Workspace and writes the operator
// declaration and the rules into two different documents, which is the shape
// this test is about.
func crossSourceWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)

	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), "languages:") {
		t.Fatal("the reference Workspace already selects a language")
	}
	additions := "languages:\n  - tei.authoring/v1\n" +
		"implementations:\n  - operator: sales.between\n    use: tei.number.within\n"
	if err := os.WriteFile(manifest, append(content, []byte(additions)...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-between-operator.tei.md"),
		[]byte(crossSourceOperatorDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "zz-between-rules.tei.md"),
		[]byte(crossSourceRuleDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	application := filepath.Join(root, "applications", "order-entry", "application.tei")
	content, err = os.ReadFile(application)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    uses validation sales.order_line.quantity_positive\n"
	if strings.Count(string(content), anchor) != 1 {
		t.Fatalf("application.tei does not hold %q exactly once", anchor)
	}
	edited := strings.Replace(string(content), anchor,
		anchor+"    uses validation sales.order_line.quantity_in_range\n", 1)
	if err := os.WriteFile(application, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The carried assignment reaches the evaluator: the rule's own bounds decide the
// answer for rows PostgreSQL returned, and every row is answered separately.
func TestACrossSourceAssignmentIsReadByTheEvaluator(t *testing.T) {
	dsn := os.Getenv("TEI_VIEW_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_VIEW_PG_DSN is unset; real PostgreSQL read not run")
	}

	// The fixture creates and seeds the disposable table this read needs, and
	// hands back the CLI built from the same tree.
	binary, _ := operatorMultiInputFixture(t)
	root := crossSourceWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying a cross-source assignment did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const ruleID = "sales.order_line.quantity_in_range"
	// The key of each row is its order_line_id, which the seed fixes: order
	// 1001 has keys 1, 2, 3 and order 1002 has keys 4, 5. Both orders are named
	// so the test fails if the assignment reached only one of them.
	for _, tc := range []struct {
		order string
		keys  map[string]string
		why   string
	}{
		{
			order: "1001",
			keys:  map[string]string{"1": "satisfied", "2": "satisfied", "3": "satisfied"},
			why:   "quantities 2, 0 and 5 are all within the rule's 0..5",
		},
		{
			order: "1002",
			keys:  map[string]string{"4": "satisfied", "5": "not-satisfied"},
			why:   "key 5 holds quantity 12, which is above the high bound 5",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			report, got := runOperatorMultiInputView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			if report.Result == nil {
				t.Fatal("the read returned no result")
			}
			if report.Result.Coverage != "complete" {
				t.Fatalf("the read did not cover the relation: %q", report.Result.Coverage)
			}
			for key, want := range tc.keys {
				answers, present := report.Result.PerRow[key]
				if !present {
					t.Fatalf("row %s has no answers: %+v", key, report.Result.PerRow)
				}
				got := answers[ruleID]
				if got != want {
					t.Fatalf("order=%s row=%s %s=%q, independently expected %q (%s)",
						tc.order, key, ruleID, got, want, tc.why)
				}
			}
		})
	}
}
