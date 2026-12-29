package workspace

import (
	"path/filepath"
	"testing"

	"tei/internal/core"
)

// The Rules of a derived input are the ones the mark declares, not the ones the
// evaluation reached.
//
// A derivation is the conjunction of its rules in written order, and the first
// rule that is not satisfied ends the conjunction: later declared rules are
// never read. If Rules followed the evaluation, the pages that print it (the
// table page and the single-record page) would show a partial list while
// telling a reader it is what the mark declared. #8141 carries the separate
// record of which rules were evaluated; this test keeps the declared field
// declared.
//
// The Expected is written from the example's authored mark: exception_granted
// declares ten rules in a stated order, and an empty approved_on makes the
// first of them (approved_on_is_stated) not satisfied.
func TestTheDerivedRulesAreTheDeclaredOnesEvenWhenTheConjunctionStops(t *testing.T) {
	loaded, err := Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	var table DecisionTable
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == core.CanonicalID("governance.exception_coverage") {
			table = candidate
		}
	}
	if table.Operator == "" {
		t.Fatal("the example states no governance.exception_coverage table")
	}
	// approved_on is an explicit empty value, so the first rule is not
	// satisfied and the conjunction stops there.
	record := Record{
		"governance.exception.valid_from":    "2026-04-01",
		"governance.exception.valid_to":      "2026-06-30",
		"governance.exception.approved_on":   "",
		"governance.exception.approved_by":   "tanaka",
		"governance.exception.approver_role": "sales-manager",
		"governance.exception.required_role": "sales-manager",
		"governance.exception.requested_by":  "sato",
		"governance.exception.evaluated_on":  "2026-08-01",
		"governance.exception.revoked_on":    "",
	}
	_, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatal(err)
	}
	if len(derived) != 2 {
		t.Fatalf("derived inputs = %d, want 2", len(derived))
	}
	// The first derivation is exception_granted: ten declared rules.
	if derived[0].Input != "exception_granted" {
		t.Fatalf("first derived input = %q, want exception_granted", derived[0].Input)
	}
	wantRules := []core.CanonicalID{
		"governance.exception.approved_on_is_stated",
		"governance.exception.approved_by_is_stated",
		"governance.exception.requested_by_is_stated",
		"governance.exception.requester_differs_from_approver",
		"governance.exception.approver_role_is_stated",
		"governance.exception.approver_role_is_the_required_role",
		"governance.exception.approved_not_after_valid_from",
		"governance.exception.approved_not_after_evaluated_on",
		"governance.exception.revocation_not_before_approval",
		"governance.exception.evaluated_before_revocation",
	}
	if got, want := len(derived[0].Rules), len(wantRules); got != want {
		t.Fatalf("exception_granted Rules = %d, want the %d the mark declares", got, want)
	}
	if got, want := len(derived[0].Rules), len(table.Derivations[0].Rules); got != want {
		t.Fatalf("exception_granted declares %d rules but Rules carries %d", want, got)
	}
	// The rules are the declared references in the mark's order, not a
	// reordering by the evaluation.
	for i, rule := range wantRules {
		if table.Derivations[0].Rules[i] != rule {
			t.Fatalf("mark Rules[%d] = %s, want %s", i, table.Derivations[0].Rules[i], rule)
		}
		if derived[0].Rules[i] != rule {
			t.Fatalf("Rules[%d] = %s, want the declared %s", i, derived[0].Rules[i], rule)
		}
	}
	// The first rule is not satisfied, so the input is false — and the
	// undecided cause is empty: a decided false is not an undecided answer.
	if derived[0].Value != "false" || derived[0].Undecided != "" {
		t.Fatalf("exception_granted = value %q undecided %q, want false with no undecided cause", derived[0].Value, derived[0].Undecided)
	}
}
