package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noOverlapNullGroupWorkspace adds the nullable group column the NULL-key case
// needs. The reference table's `item_code` is NOT NULL, so a row cannot hold an
// unknown group through it; `period_group` is nullable and is what the rule
// groups by here.
func noOverlapNullGroupWorkspace(t *testing.T) string {
	t.Helper()
	root := noOverlapWorkspace(t)
	// Add the attribute the rule groups by.
	dataPath := filepath.Join(root, "semantic", "sales", "order.tei")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	const attributes = "    attribute periodEnd type std.date\n"
	if strings.Count(string(data), attributes) != 1 {
		t.Fatalf("unexpected data document: %s", data)
	}
	edited := replaceOnce(t, string(data), attributes,
		attributes+"    attribute periodGroup type std.code\n")
	if err := os.WriteFile(dataPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	// Map it through the persistence and the read.
	installOrderLinePersistenceColumns(t, root,
		[2]string{"period_group", "sales.order_line.period_group"})
	installOrderLineResultColumns(t, root,
		[2]string{"period_group", "sales.order_line.period_group"})
	// Group by the nullable column instead of the item code.
	rulesPath := filepath.Join(root, "semantic", "sales", "zz-period-overlap.tei.md")
	rules, err := os.ReadFile(rulesPath)
	if err != nil {
		t.Fatal(err)
	}
	const grouped = "    for each sales.order_line.item_code\n"
	if strings.Count(string(rules), grouped) != 1 {
		t.Fatalf("unexpected period rule document: %s", rules)
	}
	regrouped := replaceOnce(t, string(rules), grouped,
		"    for each sales.order_line.period_group\n")
	if err := os.WriteFile(rulesPath, []byte(regrouped), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The decision in no_overlap.go names two more undecided branches beyond the
// partial read: a row whose group value is NULL (`UndecidedRelationKeyNull`)
// and a row that states no period because a date is NULL (`UndecidedValueNull`).
// Neither was observed before this test, because every earlier seed gave every
// row a group value and both dates.
//
// The rule the two branches implement, in the decision's own words: a row that
// states no period is not an overlap, and it is not a reason to answer satisfied
// either — the rule is satisfied only when every row read states a period. A
// row whose group value is unknown cannot be compared with any other row without
// guessing which group it belongs to.
//
// The expectations are written from those rows and that meaning, not read back
// from the run.

// TestANoOverlapRuleReportsAnUnknownGroupKey fixes `UndecidedRelationKeyNull`.
// The branch is reached when *both* rows of a pair hold no group value: the
// rule does not state whether two rows without a value are one group
// (no_overlap.go, "Whether two rows without a value are one group is not stated
// by the rule"). A pair where only one row lacks a value is not this branch —
// such rows are certainly not one group, so they are never compared.
//
// Order 1208 has two rows that both hold no `period_group` and overlap in time,
// which is the pair the branch speaks about.
func TestANoOverlapRuleReportsAnUnknownGroupKey(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapNullGroupWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the grouped period rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1208")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if read.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete", read.Coverage)
	}
	reason, held := read.PerRelationUndecided[noOverlapRuleID]
	if !held {
		t.Fatalf("%s is not reported undecided although one row has no group value: %+v",
			noOverlapRuleID, read.PerRelation)
	}
	if !strings.HasPrefix(reason, "relation-key-null") {
		t.Fatalf("reason=%q, want the reason that names a NULL group key", reason)
	}
	// An undecided rule is not also answered: the report states it in
	// perRelation with the word undecided and repeats the reason here.
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want the word undecided", noOverlapRuleID, answer)
	}
}

// TestANoOverlapRuleReportsARowThatStatesNoPeriod fixes `UndecidedValueNull`:
// order 1209 has a row with no last day while the rule does not say `or open`,
// so that row states no period and the rule cannot be called satisfied.
func TestANoOverlapRuleReportsARowThatStatesNoPeriod(t *testing.T) {
	binary, _ := noOverlapFixture(t)
	root := noOverlapWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace carrying the period rule did not validate: %s%s",
			validated.stdout, validated.stderr)
	}
	report, got := runRowScopedProductView(t, binary, root, "1209")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if read.Coverage != "complete" {
		t.Fatalf("coverage=%q, want complete", read.Coverage)
	}
	reason, held := read.PerRelationUndecided[noOverlapRuleID]
	if !held {
		t.Fatalf("%s is not reported undecided although a row states no last day: %+v",
			noOverlapRuleID, read.PerRelation)
	}
	if !strings.HasPrefix(reason, "value-null") {
		t.Fatalf("reason=%q, want the reason that names a NULL date", reason)
	}
	if answer := read.PerRelation[noOverlapRuleID]; answer != "undecided" {
		t.Fatalf("%s=%q, want the word undecided", noOverlapRuleID, answer)
	}
}
