package main

import (
	"strings"
	"testing"
)

// decideRequiredIf has two undecided exits. The first is the trigger not being
// read (`UndecidedValueNotFetched` naming rule.Compared); the second names
// rule.Attribute and is reached when the **required** attribute was not read
// while the trigger holds a value:
//
//	if trigger.State == ValueNotFetched { ... rule.Compared }
//	return ... rule.Attribute
//
// Enumerating the three value states against the four earlier exits shows that
// exactly one combination reaches the second exit: trigger present, required
// not fetched. Every other combination is settled or caught by the first exit:
//
//	trigger present, required not fetched -> the second exit
//
// The earlier test (cmd/tei/required_if_real_db_test.go) covered the first exit
// by leaving the trigger out of the Query. This test covers the second by leaving
// the **required attribute** out, which is the mirror change.
//
// What the rule means here: the trigger holds a value, so the rule speaks about
// the record; the required value was not brought back, so whether the record
// satisfies the implication is unknown. Answering not-satisfied would claim the
// required value is absent; answering satisfied would claim it is present.
//
// The expectation is written from that meaning, not read back from the run.

// requiredIfAttrUnreadWorkspace leaves the required attribute (reason_on) out of
// the detail Query, so the reader reports it as not fetched while the column
// still exists in the table.
func requiredIfAttrUnreadWorkspace(t *testing.T) string {
	t.Helper()
	root := requiredIfWorkspace(t)
	removeQueryColumn(t, root, "reason_on", "sales.order_line.reason_on")
	return root
}

// TestARequiredIfRuleIsUndecidedWhenTheRequiredAttributeWasNotRead fixes the
// second undecided exit of decideRequiredIf.
func TestARequiredIfRuleIsUndecidedWhenTheRequiredAttributeWasNotRead(t *testing.T) {
	binary, _ := requiredIfFixture(t)
	root := requiredIfAttrUnreadWorkspace(t)
	if validated := runCLIProcessWithStreams(t, binary, "validate", "-workspace", root); validated.code != 0 {
		t.Fatalf("the Workspace whose read omits the required attribute did not validate: %s%s",
			validated.stdout, validated.stderr)
	}

	// Order 1300's rows hold both a discount and a reason. With the reason
	// unread and the discount read, the rule speaks about each row but cannot
	// say whether it is satisfied.
	report, got := runRowScopedProductView(t, binary, root, "1300")
	if got.code != 0 || !report.OK || report.Error != nil || report.Result == nil {
		t.Fatalf("CLI failed: code=%d stdout=%s stderr=%s", got.code, got.stdout, got.stderr)
	}
	read := report.Result
	if len(read.PerRow) != 2 {
		t.Fatalf("perRow holds %d rows, want 2", len(read.PerRow))
	}
	for key, rowAnswers := range read.PerRow {
		answer, present := rowAnswers[requiredIfRuleID]
		if !present {
			t.Fatalf("row %s has no answer for %s: %+v", key, requiredIfRuleID, rowAnswers)
		}
		if answer != "undecided" {
			t.Fatalf("row %s answer=%q, want undecided: the trigger was read and the required value was not",
				key, answer)
		}
	}

	// The contrast that separates the two undecided exits: with the trigger
	// unread instead, order 1303's rows (which hold neither value) are undecided
	// for the other reason. Reading both in one test keeps the two exits from
	// being confused: this test's rows are undecided because the *required*
	// value is missing from the read, not the trigger.
	triggerUnreadRoot := requiredIfWorkspace(t)
	removeQueryColumn(t, triggerUnreadRoot, "unit_price", "sales.order_line.unit_price")
	triggerReport, triggerGot := runRowScopedProductView(t, binary, triggerUnreadRoot, "1303")
	if triggerGot.code != 0 || triggerReport.Result == nil {
		t.Fatalf("CLI failed on the trigger-unread Workspace: %s%s", triggerGot.stdout, triggerGot.stderr)
	}
	for key, rowAnswers := range triggerReport.Result.PerRow {
		if answer := rowAnswers[requiredIfRuleID]; answer != "undecided" {
			t.Fatalf("trigger-unread row %s answer=%q, want undecided", key, answer)
		}
	}

	// A fully read Workspace answers the same order satisfied or not, never
	// undecided: the undecided above comes from the missing column.
	fullRoot := requiredIfWorkspace(t)
	fullReport, fullGot := runRowScopedProductView(t, binary, fullRoot, "1300")
	if fullGot.code != 0 || fullReport.Result == nil {
		t.Fatalf("CLI failed on the fully read Workspace: %s%s", fullGot.stdout, fullGot.stderr)
	}
	for key, rowAnswers := range fullReport.Result.PerRow {
		answer := rowAnswers[requiredIfRuleID]
		if answer == "undecided" {
			t.Fatalf("fully read row %s is undecided: the answer depends on the read, not on the data", key)
		}
		if !strings.HasPrefix(answer, "satisfied") && !strings.HasPrefix(answer, "not-satisfied") {
			t.Fatalf("fully read row %s answer=%q, want a decided answer", key, answer)
		}
	}
}
