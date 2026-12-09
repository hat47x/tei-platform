package decisiongen_test

import (
	"math/big"
	"testing"

	"tei/internal/codegen/decisiongen"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// The page and the list say whether a table can become a Go function, and why
// not (§81). That answer is stated by workspace.DecisionCodegenVerdictFor,
// which lists the generator's conditions instead of calling the generator (§81.3).
// The generator itself decides with its own code.
//
// Two statements of the same rule can drift: the verdict could say "lowerable"
// about a table the generator refuses, and a reader would then wait for a
// generated function that never appears. This file holds the two to the same
// answer, the way §76 holds the two evaluators to the same answer.
//
// The comparison is the point, not either answer: the cases below are tables a
// reader would write, and each states that both must agree.

// conformanceNumberInput declares a number input.
func conformanceNumberInput(name string) semantic.OperatorInputDeclaration {
	return semantic.OperatorInputDeclaration{Name: name, Type: semantic.OperatorInputNumber}
}

// conformanceRange states a closed number range.
func conformanceRange(lower, upper string) syntax.DecisionRange {
	value := syntax.DecisionRange{LowerClosed: true, UpperClosed: true}
	parsed, ok := new(big.Rat).SetString(lower)
	if !ok {
		panic("bad lower " + lower)
	}
	value.Lower = parsed
	parsed, ok = new(big.Rat).SetString(upper)
	if !ok {
		panic("bad upper " + upper)
	}
	value.Upper = parsed
	return value
}

// verdictCases returns the tables the two statements are held to. Each is a
// shape a reader would write: a plain table, an ordered one, a policy the syntax
// does not read, a table with no rows, and an input kind the generator does not
// lower.
func verdictCases(t *testing.T) []struct {
	name  string
	table workspace.DecisionTable
} {
	t.Helper()
	plain := func() workspace.DecisionTable {
		return workspace.DecisionTable{
			Operator:  core.MustCanonicalID("sales.rate"),
			File:      "semantic/sales/decisions.tei.md",
			HitPolicy: syntax.DecisionHitPolicyUnique,
			Inputs: []workspace.DecisionInput{
				{Name: "purchase_amount", Input: conformanceNumberInput("purchase_amount")},
			},
			Rows: []workspace.DecisionTableRow{
				{
					Conditions: []workspace.DecisionCellValue{
						{Kind: syntax.DecisionCellNumberRange, RangeValue: conformanceRange("0", "10000")},
					},
					Answer: "1",
				},
			},
		}
	}
	ordered := plain()
	ordered.Operator = core.MustCanonicalID("sales.final_rate")
	ordered.After = []workspace.DecisionDependency{
		{Operator: core.MustCanonicalID("sales.rate"), Takes: "band"},
	}
	noRows := plain()
	noRows.Rows = nil
	unknownPolicy := plain()
	unknownPolicy.HitPolicy = syntax.DecisionHitPolicy("collect")
	// An input kind the generator names but does not lower: a date.
	dateInput := plain()
	dateInput.Inputs = []workspace.DecisionInput{
		{Name: "ordered_on", Input: semantic.OperatorInputDeclaration{Name: "ordered_on", Type: semantic.OperatorInputDate}},
	}
	dateInput.Rows = []workspace.DecisionTableRow{
		{
			Conditions: []workspace.DecisionCellValue{
				{Kind: syntax.DecisionCellExactValue, ExactValue: "2026-01-01"},
			},
			Answer: "1",
		},
	}
	return []struct {
		name  string
		table workspace.DecisionTable
	}{
		{"plain", plain()},
		{"ordered", ordered},
		{"no rows", noRows},
		{"unknown policy", unknownPolicy},
		{"date input", dateInput},
	}
}

// The verdict and the generator agree on every case: both accept, or both
// refuse. This is the assertion that keeps a reader from being told "lowerable"
// about a table the generator will not produce.
func TestCodegenVerdictAndGeneratorAgree(t *testing.T) {
	for _, tc := range verdictCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			verdict := workspace.DecisionCodegenVerdictFor(tc.table)
			_, err := decisiongen.Generate(tc.table, "main")
			generated := err == nil
			if verdict.Lowerable != generated {
				t.Fatalf("verdict says lowerable=%v but the generator lowered=%v (verdict reason %q, generator error %v)",
					verdict.Lowerable, generated, verdict.Reason, err)
			}
			// A refusal states a reason, and an acceptance states none: a page
			// shows the reason only when there is one.
			if verdict.Lowerable && verdict.Reason != "" {
				t.Fatalf("a lowerable table states a reason: %q", verdict.Reason)
			}
			if !verdict.Lowerable && verdict.Reason == "" {
				t.Fatalf("a table the generator refuses states no reason")
			}
		})
	}
}
