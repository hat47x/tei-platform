package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The text existential duals were decided on rows PostgreSQL returned with
// `coverage: complete` (cmd/tei/text_existential_real_db_test.go). The partial
// side was fixed only by synthetic tests.
//
// This test reuses the text duals' own Workspace and rows, and makes the read
// partial by removing the `covers sales.order.lines` declaration: the same
// Query returns the same rows, but nothing states that they are every line of
// the order.
//
// The rule is the duality's witness side: a row that was read and states the
// thing settles the rule whatever else is unknown. A read that saw no witness
// cannot settle it, because an unread row may hold one.
//
// The expectations are written from the seed's text values and the operators'
// meaning, not read back from the run. The one difference from the
// complete-coverage test is the case where no witness was read: there it is
// `not-satisfied` (every row was seen), here it is `undecided` (an unread row
// may hold one).
//
//	 order 1070: codes 'A-100', ''       -> an empty code and a differing code were read
//	   some-empty:           '' is a witness            -> satisfied
//	   some-different-from:  'B-200' vs 'A-100' is a witness -> satisfied
//	 order 1071: codes 'A-100', 'A-100'  -> no empty code was read
//	   some-empty:           no witness, an unread row may hold one -> undecided
//	   some-different-from:  second row differs from its expected     -> satisfied
//	 order 1072: codes 'B-200', 'C-300'  -> neither equals its expected
//	   some-empty:           no empty code was read  -> undecided
//	   some-different-from:  both rows differ        -> satisfied

func TestTextExistentialDualsDecidePartialReadsFromPostgres(t *testing.T) {
	binary, _ := textExistentialFixture(t)
	root := textExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the text existential rules: %s%s",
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

	const (
		someEmpty     = "sales.order.lines.some_empty_code"
		someDifferent = "sales.order.lines.some_other_code"
	)
	for _, tc := range []struct {
		order     string
		wantRows  int
		empty     string
		different string
		why       string
	}{
		{
			order: "1070", wantRows: 2,
			empty: "satisfied", different: "satisfied",
			why: "one row holds an empty code and the other differs from its expected code, so both questions have a witness",
		},
		{
			order: "1071", wantRows: 2,
			empty: "undecided", different: "satisfied",
			why: "no read row holds an empty code, and a partly read relation cannot say none does; one row differs, which settles the other question",
		},
		{
			order: "1072", wantRows: 2,
			empty: "undecided", different: "satisfied",
			why: "no read row holds an empty code, so that question is unsettled; both rows differ from their expected code, which settles the other",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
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
			for _, want := range []struct {
				rule   string
				answer string
			}{
				{rule: someEmpty, answer: tc.empty},
				{rule: someDifferent, answer: tc.different},
			} {
				answer, present := read.PerRelation[want.rule]
				if !present {
					t.Fatalf("%s is absent from perRelation: %+v", want.rule, read.PerRelation)
				}
				if answer != want.answer {
					t.Fatalf("%s=%q, independently expected %q (%s)",
						want.rule, answer, want.answer, tc.why)
				}
				if want.answer == "undecided" {
					reason, held := read.PerRelationUndecided[want.rule]
					if !held || !strings.HasPrefix(reason, "relation-partially-read") {
						t.Fatalf("%s undecided=%v, want reason relation-partially-read",
							want.rule, read.PerRelationUndecided)
					}
				} else if reason, held := read.PerRelationUndecided[want.rule]; held {
					t.Fatalf("%s is also reported undecided (%q): %+v",
						want.rule, reason, read.PerRelationUndecided)
				}
			}
		})
	}
}
