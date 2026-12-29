package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/workspace"
)

// `tei view` applies a decision table to the rows it read. A table whose inputs
// do not resolve is skipped (§65.2), and the skip is now stated (§84): a skip
// nobody sees reads as "this decision agreed with the rows", which it did not.
//
// Two reasons read the same to the rows and differ to the reader, and this file
// fixes which words each one gets. The expected words are written here from the
// meaning, not read back from the renderer.

// An input fed by an earlier decision is not a row item: reading more rows will
// never supply it, so the reader has to decide the earlier decision first.
func TestDecisionNotAppliedNamesAFeedFromAnEarlierDecision(t *testing.T) {
	table := workspace.DecisionTable{
		Operator: "sales.final_rate",
		File:     "semantic/sales/decisions.tei.md",
		After: []workspace.DecisionDependency{
			{Operator: core.MustCanonicalID("sales.rate"), Takes: "band"},
		},
	}
	reason := decisionNotAppliedReason(core.MustCanonicalID("order_line"), table, "band", nil)
	// The reason names the input, the earlier decision, and that no read of
	// these rows can supply it.
	for _, want := range []string{
		"band",
		"sales.rate",
		"reading the rows cannot supply it",
	} {
		if !strings.Contains(reason, want) {
			t.Fatalf("reason = %q, want it to contain %q", reason, want)
		}
	}
	// It must not be the other reason: the two differ in what the reader does
	// next, so one must not read like the other.
	if strings.Contains(reason, "the rows of") {
		t.Fatalf("a fed input was reported as a missing row item: %q", reason)
	}
}

// An input the rows simply do not carry may be supplied by a read of another
// Data: reading more could settle it.
func TestDecisionNotAppliedNamesAMissingRowItem(t *testing.T) {
	table := workspace.DecisionTable{
		Operator: "sales.final_rate",
		File:     "semantic/sales/decisions.tei.md",
	}
	reason := decisionNotAppliedReason(core.MustCanonicalID("order_line"), table, "band", nil)
	for _, want := range []string{"order_line", "band", "do not carry the input"} {
		if !strings.Contains(reason, want) {
			t.Fatalf("reason = %q, want it to contain %q", reason, want)
		}
	}
	// A table with no order is not described as a fed input.
	if strings.Contains(reason, "fed by the earlier decision") {
		t.Fatalf("a missing row item was reported as a fed input: %q", reason)
	}
}

// The feed is the one that supplies the unresolved input, not just any order the
// table states: a table applied after two decisions names the right one.
func TestDecisionNotAppliedNamesTheDecisionThatFeedsTheInput(t *testing.T) {
	table := workspace.DecisionTable{
		Operator: "sales.final_rate",
		File:     "semantic/sales/decisions.tei.md",
		After: []workspace.DecisionDependency{
			{Operator: core.MustCanonicalID("sales.audit")},
			{Operator: core.MustCanonicalID("sales.rate"), Takes: "band"},
		},
	}
	reason := decisionNotAppliedReason(core.MustCanonicalID("order_line"), table, "band", nil)
	if !strings.Contains(reason, "sales.rate") {
		t.Fatalf("reason = %q, want the decision that feeds band (sales.rate)", reason)
	}
	if strings.Contains(reason, "sales.audit") {
		t.Fatalf("reason = %q, want the feeding decision, not the other order", reason)
	}
}
