package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The truth existential duals were decided on rows PostgreSQL returned with
// `coverage: complete` (cmd/tei/truth_existential_real_db_test.go). The partial
// side was fixed only by synthetic tests, exactly as the number and presence
// duals were before this and the sibling tests closed them.
//
// This test reuses the truth duals' own Workspace and rows, and makes the read
// partial the way the reference binding allows without touching the SQL:
// removing the `covers sales.order.lines` declaration. The same Query returns
// the same rows, but nothing states that they are every line of the order.
//
// The rule the partial path implements is the duality's witness side: a row
// that was read and states the thing settles the rule whatever else is unknown.
// A read that saw no witness cannot settle it, because an unread row may hold
// one.
//
// The expectations are written from the seed's truth values and the operators'
// meaning, not read back from the run:
//
//	 order 1060: settled true, false  -> both existentials have a witness
//	   some-is-true:  a true was read   -> satisfied
//	   some-is-false: a false was read  -> satisfied
//	 order 1061: settled true, true   -> only "some true" has a witness
//	   some-is-true:  a true was read   -> satisfied
//	   some-is-false: no false was read, and a partial read cannot say none
//	                   exists                       -> undecided
//	 order 1062: settled false, false -> only "some false" has a witness
//	   some-is-true:  a false was read  -> satisfied
//	   some-is-false: no true was read  -> satisfied
//
// A partial read only changes the answer when the witness is missing, so the
// three orders separate the two behaviours.

func TestTruthExistentialDualsDecidePartialReadsFromPostgres(t *testing.T) {
	binary, _ := truthExistentialFixture(t)
	root := truthExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the truth existential rules: %s%s",
			validated.stdout, validated.stderr)
	}

	// Removing the `covers` declaration is the only change: the same Query
	// reads the same rows, but nothing states that they are every line.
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
		someTrue  = "sales.order.lines.some_settled"
		someFalse = "sales.order.lines.some_unsettled"
	)
	for _, tc := range []struct {
		order     string
		wantRows  int
		someTrue  string
		someFalse string
		why       string
	}{
		{
			order: "1060", wantRows: 2,
			someTrue: "satisfied", someFalse: "satisfied",
			why: "the two lines hold true and false, so each existential question has a witness",
		},
		{
			order: "1061", wantRows: 2,
			someTrue: "satisfied", someFalse: "undecided",
			why: "both lines hold true, so a partly read relation witnessed 'some true' and cannot say 'no false'",
		},
		{
			order: "1062", wantRows: 2,
			someTrue: "undecided", someFalse: "satisfied",
			why: "both lines hold false, so a partly read relation witnessed 'some false' and cannot say 'no true'",
		},
	} {
		t.Run("order "+tc.order, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			// The removed declaration is what makes the read partial; the
			// answers' meaning only holds once that is true.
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
				{rule: someTrue, answer: tc.someTrue},
				{rule: someFalse, answer: tc.someFalse},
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
						t.Fatalf("%s undecided=%v, want reason relation-partially-read", want.rule, read.PerRelationUndecided)
					}
				} else if reason, held := read.PerRelationUndecided[want.rule]; held {
					t.Fatalf("%s is also reported undecided (%q): %+v", want.rule, reason, read.PerRelationUndecided)
				}
			}
		})
	}
}
