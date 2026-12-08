package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// no_overlap_real_db_test.go covers the complete and partial sides of a period
// rule whose two ends are both stated. Two branches of the same decision are
// left: `or open` (a row with no last day is a period that never ends) and
// `for each` (rows are compared only with rows that share a value, so two
// periods of different keys may overlap).
//
// Both are stated in no_overlap.go's own comment — "A row without a last day is
// a period that never ends only when the rule says so (OpenEnded). With GroupBy,
// two rows are compared only when they hold the same value for it." — so both
// can be fixed from the rule's meaning.
//
// The expectations are written from the seeded periods and that meaning, not
// read back from the run.

// noOverlapOpenWorkspace adds `or open` to the period rule: a NULL last day
// means the period has not ended.
func noOverlapOpenWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	rulesPath := filepath.Join(root, "semantic", "sales", "zz-period-overlap.tei.md")
	data, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatal(err)
	}
	const stated = "  sales.order_line.period_start until sales.order_line.period_end\n"
	if strings.Count(string(data), stated) != 1 {
		t.Fatalf("unexpected period rule document: %s", data)
	}
	open := strings.Replace(string(data), stated,
		"  sales.order_line.period_start until sales.order_line.period_end or open\n", 1)
	if err := os.WriteFile(rulesPath, []byte(open), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAnOpenEndedPeriodRuleIsDecidedFromRealPostgresRows fixes the `or open`
// branch: a row with no last day overlaps anything that starts later, because
// the period never ends.
func TestAnOpenEndedPeriodRuleIsDecidedFromRealPostgresRows(t *testing.T) {
	binary, dsn := noOverlapFixture(t)
	root := noOverlapOpenWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the open-ended period rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "an open period overlaps a later period", order: "1203",
			answer: "not-satisfied",
			why:    "04-01 with no last day never ends, so it covers 05-01..05-31 and the two periods share days",
		},
		{
			name: "two open periods overlap", order: "1204",
			answer: "not-satisfied",
			why:    "both periods are open from April, so they share every day from the later start onward",
		},
		{
			name: "an open period starts after a closed one", order: "1205",
			answer: "satisfied",
			why:    "04-01..04-30 is closed and 05-01 is open; the open period starts after the closed one ends, so they share no day",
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
			if read.Coverage != "complete" {
				t.Fatalf("coverage=%q, want complete", read.Coverage)
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if reason, held := read.PerRelationUndecided[noOverlapRuleID]; held {
				t.Fatalf("%s is also reported undecided (%q) on a complete read", noOverlapRuleID, reason)
			}
		})
	}
}

// TestAPeriodRuleWithGroupByComparesWithinOneGroup fixes the `for each` branch:
// rows of different groups may overlap, rows of the same group may not. The
// rule written by noOverlapWorkspace already carries the grouping.
func TestAPeriodRuleWithGroupByComparesWithinOneGroup(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the grouped period rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	for _, tc := range []struct {
		name   string
		order  string
		answer string
		why    string
	}{
		{
			name: "different groups overlap but are not compared", order: "1206",
			answer: "satisfied",
			why:    "M-100 04-01..04-30 and N-200 04-15..05-31 share days, but they are different items, so the rule does not compare them",
		},
		{
			name: "the same group overlaps its own row", order: "1207",
			answer: "not-satisfied",
			why:    "both rows are M-100 and their periods share a day, so the rule compares them and finds an overlap",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, got := runRowScopedProductView(t, binary, root, tc.order)
			if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
				t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
			}
			read := report.Result
			if read.Coverage != "complete" {
				t.Fatalf("coverage=%q, want complete", read.Coverage)
			}
			answer, present := read.PerRelation[noOverlapRuleID]
			if !present {
				t.Fatalf("%s is absent from perRelation: %+v", noOverlapRuleID, read.PerRelation)
			}
			if answer != tc.answer {
				t.Fatalf("%s=%q, independently expected %q (%s)", noOverlapRuleID, answer, tc.answer, tc.why)
			}
			if reason, held := read.PerRelationUndecided[noOverlapRuleID]; held {
				t.Fatalf("%s is also reported undecided (%q) on a complete read", noOverlapRuleID, reason)
			}
		})
	}
}
