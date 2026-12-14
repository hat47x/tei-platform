package decisiongen_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/decisiongen"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A decision may state that it is applied after another, and that the earlier
// answer feeds one of its inputs (§61, §78). The generator lowers a table into
// a Go function that reads the record it is given. It cannot decide the earlier
// decision: there is no Workspace in the generated program, and no earlier
// answer to feed.
//
// So the generator must refuse such a table rather than lower it into a
// function that quietly ignores the order and the feed. A generated function
// that ignored them would answer from an input the caller never set, and the
// reader who wrote `takes` would believe the answer came from the earlier
// decision. This file fixes that refusal.
//
// The table below is written here from the mark, not read back from the
// generator.

// orderedTable is a decision applied after another, reading that answer as one
// of its inputs.
func orderedTable() workspace.DecisionTable {
	return workspace.DecisionTable{
		Operator:  core.MustCanonicalID("sales.final_rate"),
		File:      "semantic/sales/decisions.tei.md",
		HitPolicy: syntax.DecisionHitPolicyUnique,
		Inputs: []workspace.DecisionInput{
			{Name: "purchase_amount", Input: semantic.OperatorInputDeclaration{Name: "purchase_amount", Type: semantic.OperatorInputNumber}},
			{Name: "band", Input: semantic.OperatorInputDeclaration{Name: "band", Type: semantic.OperatorInputNumber}},
		},
		Rows: []workspace.DecisionTableRow{
			{
				Conditions: []workspace.DecisionCellValue{
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("0", true, "10000", true)},
					{Kind: syntax.DecisionCellNumberRange, RangeValue: decisionRange("1", true, "1", true)},
				},
				Answer: "10",
			},
		},
		After: []workspace.DecisionDependency{
			{Operator: core.MustCanonicalID("sales.rate"), Takes: "band"},
		},
	}
}

// The generator refuses a table whose mark states an order and a feed, because
// a generated function has no earlier decision to decide and no answer to
// offer. Refusing is the honest answer: lowering it would produce a function
// that answers from an input nothing set.
func TestGeneratedDecisionRefusesATableWithAnOrderAndFeed(t *testing.T) {
	table := orderedTable()
	generated, err := decisiongen.Generate(table, "main")
	if err == nil {
		t.Fatalf("the generator lowered a table with an order and a feed:\n%s", generated)
	}
	// The refusal names the decision that cannot be lowered, so the reader
	// knows which table to change.
	if !strings.Contains(err.Error(), "sales.final_rate") {
		t.Fatalf("message = %q, want it to name the decision", err.Error())
	}
	// The refusal says why: the generated function cannot decide the earlier
	// decision, and it does not have its answer.
	for _, want := range []string{"after", "sales.rate"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("message = %q, want it to name %q", err.Error(), want)
		}
	}
}

// A table that states an order without a feed is refused too: the order alone
// still means the earlier decision is decided first, and the generated function
// cannot decide it.
func TestGeneratedDecisionRefusesATableWithAnOrderOnly(t *testing.T) {
	table := orderedTable()
	table.After = []workspace.DecisionDependency{
		{Operator: core.MustCanonicalID("sales.rate")},
	}
	if _, err := decisiongen.Generate(table, "main"); err == nil {
		t.Fatalf("the generator lowered a table with an order and no feed")
	}
}

// A table with no order lowered before this change and must still lower: the
// refusal is about the order, not about every table.
func TestGeneratedDecisionStillLowersATableWithNoOrder(t *testing.T) {
	table := orderedTable()
	table.After = nil
	if _, err := decisiongen.Generate(table, "main"); err != nil {
		t.Fatalf("the generator refused a table with no order: %v", err)
	}
}
