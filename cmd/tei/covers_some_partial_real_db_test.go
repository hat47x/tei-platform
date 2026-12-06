package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The design record (plan/design/RULE_NORMAL_FORM_AND_OPERATOR_SIGNATURE_
// DECISION_2026-11.md §15.5) states what the reader's verification must cover:
//
//	"complete と partial（`covers some`/`LIMIT`）の両方を実DBの行で、反例を
//	 実装から独立に手で決めた期待と照合する"
//
// The complete side is covered by the tests that ship with each kind. The
// partial side so far was reached only by *removing* a `covers` declaration, which
// is one of the sixteen reasons QualifyHeaderDetailCoverage gives (measured: it
// returns sixteen `partial(...)` reasons, and a real-database test names one of
// them). `covers some` is the product's own way of stating that a Query returns
// only some rows, so it is the partial side's stated form rather than a missing
// statement, and it deserves its own observation.
//
// This test states `covers some` in place of `covers <relation>` and checks that
// the rules answer as the partial rule says: a counterexample that was read
// refutes the rule whatever else is unknown, and a relation that was only partly
// read and holds no counterexample cannot be called satisfied.
//
// The expectations are written from the seeded periods and the rules' meaning,
// not read back from the run.

// noOverlapCoversSomeWorkspace replaces `covers sales.order.lines` with
// `covers some`, which is the binding's own statement that the Query returns
// only some of the relation's rows.
func noOverlapCoversSomeWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const declaration = "    covers sales.order.lines\n"
	if strings.Count(string(binding), declaration) != 1 {
		t.Fatalf("unexpected reference binding: %s", binding)
	}
	stated := replaceOnce(t, string(binding), declaration, "    covers some\n")
	if err := os.WriteFile(bindingPath, []byte(stated), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestACoversSomeBindingIsReportedPartialAndDecidesRows fixes the stated partial
// form on real PostgreSQL rows.
func TestACoversSomeBindingIsReportedPartialAndDecidesRows(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapCoversSomeWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace stating `covers some` did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "an overlap was read", order: "1200",
			answer: "not-satisfied",
			why:    "a shared day was read; seeing it settles the rule even though the binding says only some rows are returned",
		},
		{
			name: "no overlap was read", order: "1202",
			answer: "undecided",
			why:    "the read rows are apart, but the binding itself says the Query returns only some rows, so satisfied cannot be claimed",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			if strings.Contains(got.stdout, dsn) {
				t.Fatal("the database connection string appeared in the JSON output")
			}
			read := report.Result
			// `covers some` is the binding saying it returns only some rows, so
			// the read is partial however many rows it returned.
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial: the binding states `covers some`", read.Coverage)
			}
			if len(read.Rows) != 2 {
				t.Fatalf("rows=%d, want the two seeded rows", len(read.Rows))
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[noOverlapRuleID]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s undecided=%v, want reason relation-partially-read",
						noOverlapRuleID, read.PerRelationUndecided)
				}
			}
		})
	}
}
