package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The day existential duals were decided on rows PostgreSQL returned with
// `coverage: complete` (cmd/tei/day_not_after_real_db_test.go). The partial
// side was fixed only by synthetic tests.
//
// This test reuses the day duals' own Workspace and rows, and makes the read
// partial by removing the `covers sales.order.lines` declaration: the same
// Query returns the same rows, but nothing states that they are every line of
// the order.
//
// The rule is the duality's witness side: a row that was read and is shipped
// after the cut-off settles "some row is after" whatever else is unknown. A
// read that saw no such row cannot settle it, because an unread row may have
// been shipped after the cut-off.
//
// The cut-off is 2026-04-01 and it is inclusive for the universal rule
// (`not after` holds when equal), so a row shipped exactly on 04-01 is NOT a
// witness for "some row is after". That is the distinction the 2002 order
// exercises on complete coverage, and it must not be blurred by a partial read.
//
// The expectations are written from the seed's dates and the operators'
// meaning, not read back from the run:
//
//	 order 2001: shipped 03-31, 04-02, 05-01 -> two rows are after 04-01
//	   some-after: 04-02 and 05-01 are witnesses        -> satisfied
//	 order 2002: shipped 04-01, 03-15 -> 04-01 is on the cut-off (not after it)
//	   some-after: no row is after the cut-off, and a partly read relation
//	               cannot say none is                     -> undecided

func TestDayExistentialDualsDecidePartialReadsFromPostgres(t *testing.T) {
	binary, _ := dayNotAfterFixture(t)
	root := dayNotAfterWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the day dual rules: %s%s",
			validated.stdout, validated.stderr)
	}

	bindingPath := filepath.Join(root, "applications", "order-entry", "realizations", "header-detail", "order-lines.tei")
	binding, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const declaration = "    covers sales.order.lines\n"
	if strings.Count(string(binding), declaration) != 1 {
		t.Fatalf("unexpected reference binding: %s", binding)
	}
	undeclared := strings.Replace(string(binding), declaration, "", 1)
	if err := os.WriteFile(bindingPath, []byte(undeclared), 0o644); err != nil {
		t.Fatal(err)
	}
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace without the covers declaration did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	const someRule = "sales.order.lines.some_shipped_after_april"
	for _, tc := range []struct {
		name     string
		order    string
		wantRows int
		answer   string
		why      string
	}{
		{
			name: "order 2001", order: "2001", wantRows: 3,
			answer: "satisfied",
			why:    "04-02 and 05-01 were shipped after the 04-01 cut-off, which is a witness; the unread part cannot remove it",
		},
		{
			name: "order 2002", order: "2002", wantRows: 2,
			answer: "undecided",
			why:    "04-01 is on the cut-off and 03-15 is before it, so no read row is a witness, and a partly read relation cannot say none is",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			if read.Coverage != "partial" {
				t.Fatalf("coverage=%q, want partial: the covers declaration was removed", read.Coverage)
			}
			if len(read.Rows) != tc.wantRows {
				t.Fatalf("rows=%d, want %d", len(read.Rows), tc.wantRows)
			}
			answer, present := read.PerRelation[someRule]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", someRule, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", someRule, answer, tc.answer, tc.why)
			}
			if tc.answer == "undecided" {
				reason, held := read.PerRelationUndecided[someRule]
				if !held || !strings.HasPrefix(reason, "relation-partially-read") {
					t.Fatalf("%s undecided=%v, want reason relation-partially-read",
						someRule, read.PerRelationUndecided)
				}
			} else if reason, held := read.PerRelationUndecided[someRule]; held {
				t.Fatalf("%s is also reported undecided (%q): %+v", someRule, reason, read.PerRelationUndecided)
			}
		})
	}
}
