package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The any existential duals were decided on rows PostgreSQL returned with
// `coverage: complete` (cmd/tei/any_existential_real_db_test.go). The partial
// side was fixed only by synthetic tests.
//
// This test reuses the any duals' own Workspace and rows, and makes the read
// partial by removing the `covers sales.order.lines` declaration: the same
// Query returns the same rows, but nothing states that they are every line of
// the order.
//
// The rule is the duality's witness side: a row that was read and states the
// thing settles the rule whatever else is unknown. A read that saw no witness
// cannot settle it, because an unread row may hold one.
//
// The `any` pairing inverts, which is why both rules must be read off the same
// rows rather than assumed: `some-same-as` asks whether any row's code equals
// its expected code, and `some-different-from` asks whether any row's code
// differs from it. One row cannot satisfy both, so an order where every read
// row agrees leaves the "differs" question without a witness.
//
// The expectations are written from the seed's code pairs and the operators'
// meaning, not read back from the run:
//
//	 order 1080: ('A-100','A-100'), ('A-100','A-100') -> both rows agree
//	   some-same-as:        a agreeing row was read    -> satisfied
//	   some-different-from: no differing row was read, and a partial read
//	                        cannot say none exists     -> undecided
//	 order 1081: ('A-100','A-100'), ('B-200','A-100') -> one of each
//	   some-same-as:        the first row agrees        -> satisfied
//	   some-different-from: the second row differs      -> satisfied
//	 order 1082: ('B-200','A-100'), ('C-300','A-100') -> both rows differ
//	   some-same-as:        no agreeing row was read    -> undecided
//	   some-different-from: both rows differ            -> satisfied

func TestAnyExistentialDualsDecidePartialReadsFromPostgres(t *testing.T) {
	binary, _ := anyExistentialFixture(t)
	root := anyExistentialWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace could not validate the any existential rules: %s%s",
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
		someSame      = "sales.order.lines.some_code_is_expected"
		someDifferent = "sales.order.lines.some_code_differs"
	)
	for _, tc := range []struct {
		order     string
		wantRows  int
		same      string
		different string
		why       string
	}{
		{
			order: "1080", wantRows: 2,
			same: "satisfied", different: "undecided",
			why: "both read rows agree with their expected code, so no differing row was seen and a partly read relation cannot say none exists",
		},
		{
			order: "1081", wantRows: 2,
			same: "satisfied", different: "satisfied",
			why: "one row agrees and the other differs, so each question has a witness",
		},
		{
			order: "1082", wantRows: 2,
			same: "undecided", different: "satisfied",
			why: "both read rows differ from their expected code, so no agreeing row was seen and a partly read relation cannot say none exists",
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
				{rule: someSame, answer: tc.same},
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
