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

// §82.6 said this conformance test passed five shapes only: an input kind, a
// policy and an order were never combined. This file states the matrix those
// three dimensions make, so a combination a reader would write is held to the
// same answer on both sides.
//
// The verdict (workspace.DecisionCodegenVerdictFor) lists the generator's
// conditions instead of calling the generator; the generator decides with its
// own code (§81.3, §82). The two statements of one rule must agree on every
// combination, not on five examples: a verdict that says "lowerable" about a
// table the generator refuses leaves a reader waiting for a function that never
// appears.
//
// The dimensions below are taken from the code, not from the current cases:
//
//   - input kinds: the ones the semantic model names (number, text, truth,
//     date, any)
//   - hit policies: the ones the syntax reads (unique, first) and one it does
//     not (collect)
//   - order: absent, or stated with a `takes` binding
//
// The generator accepts number/text/truth inputs, unique/first policies, a
// table with rows, and no order. Every other combination is refused by both.

// matrixInputKinds are the input kinds the semantic model declares.
var matrixInputKinds = []struct {
	name string
	kind semantic.OperatorInput
	// condition is the cell a row states for this kind. It is what the table
	// would read, so the generator's acceptance is about the kind, not about an
	// empty cell.
	condition workspace.DecisionCellValue
}{
	{
		name:      "number",
		kind:      semantic.OperatorInputNumber,
		condition: workspace.DecisionCellValue{Kind: syntax.DecisionCellNumberRange, RangeValue: matrixRange("0", "10000")},
	},
	{
		name:      "text",
		kind:      semantic.OperatorInputText,
		condition: workspace.DecisionCellValue{Kind: syntax.DecisionCellExactValue, ExactValue: "north"},
	},
	{
		name:      "truth",
		kind:      semantic.OperatorInputTruth,
		condition: workspace.DecisionCellValue{Kind: syntax.DecisionCellExactValue, ExactValue: "true"},
	},
	{
		name:      "date",
		kind:      semantic.OperatorInputDate,
		condition: workspace.DecisionCellValue{Kind: syntax.DecisionCellExactValue, ExactValue: "2026-01-01"},
	},
	{
		name:      "any",
		kind:      semantic.OperatorInputAny,
		condition: workspace.DecisionCellValue{Kind: syntax.DecisionCellExactValue, ExactValue: "north"},
	},
}

// matrixPolicies are the hit policies the syntax reads and one it does not.
var matrixPolicies = []struct {
	name   string
	policy syntax.DecisionHitPolicy
}{
	{"unique", syntax.DecisionHitPolicyUnique},
	{"first", syntax.DecisionHitPolicyFirst},
	{"unread policy", syntax.DecisionHitPolicy("collect")},
}

// matrixRange states a closed number range.
func matrixRange(lower, upper string) syntax.DecisionRange {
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

// matrixTable states a table over the given input kind, policy and order.
func matrixTable(kind semantic.OperatorInput, condition workspace.DecisionCellValue, policy syntax.DecisionHitPolicy, ordered bool) workspace.DecisionTable {
	operator := core.CanonicalID("sales.matrix_rate")
	table := workspace.DecisionTable{
		Operator:  operator,
		File:      "semantic/sales/decisions.tei.md",
		HitPolicy: policy,
		Inputs: []workspace.DecisionInput{
			{Name: "value", Input: semantic.OperatorInputDeclaration{Name: "value", Type: kind}},
		},
		Rows: []workspace.DecisionTableRow{
			{
				Conditions: []workspace.DecisionCellValue{condition},
				Answer:     "1",
			},
		},
	}
	if ordered {
		table.Operator = core.CanonicalID("sales.matrix_final")
		table.After = []workspace.DecisionDependency{
			{Operator: core.CanonicalID("sales.matrix_rate"), Takes: "value"},
		}
	}
	return table
}

// TestCodegenVerdictAndGeneratorAgreeOnTheWholeMatrix holds the two statements
// to the same answer on every combination of input kind, hit policy and order.
func TestCodegenVerdictAndGeneratorAgreeOnTheWholeMatrix(t *testing.T) {
	cases := 0
	for _, kind := range matrixInputKinds {
		for _, policy := range matrixPolicies {
			for _, ordered := range []bool{false, true} {
				name := kind.name + "/" + policy.name
				if ordered {
					name += "/ordered"
				}
				table := matrixTable(kind.kind, kind.condition, policy.policy, ordered)
				t.Run(name, func(t *testing.T) {
					verdict := workspace.DecisionCodegenVerdictFor(table)
					_, err := decisiongen.Generate(table, "main")
					generated := err == nil
					if verdict.Lowerable != generated {
						t.Fatalf("verdict says lowerable=%v but the generator lowered=%v (verdict reason %q, generator error %v)",
							verdict.Lowerable, generated, verdict.Reason, err)
					}
					// A refusal states a reason, and an acceptance states none.
					if verdict.Lowerable && verdict.Reason != "" {
						t.Fatalf("a lowerable table states a reason: %q", verdict.Reason)
					}
					if !verdict.Lowerable && verdict.Reason == "" {
						t.Fatalf("a table the generator refuses states no reason")
					}
				})
				cases++
			}
		}
	}
	t.Logf("the matrix held %d combinations (input kinds × policies × order) to one answer", cases)
}

// TestTheMatrixCoversEveryKindAndPolicyStatesWhatItHolds keeps the claim about
// coverage honest: if a new input kind or hit policy is added to the semantic
// model, this test does not grow by itself, and §82.6's words about the matrix
// would be too wide.
//
// The lists are written here; a kind or policy missing from them is reported so
// the reader knows the matrix is a choice, not a proof over everything.
func TestTheMatrixNamesEveryKindAndPolicy(t *testing.T) {
	knownKinds := map[semantic.OperatorInput]bool{
		semantic.OperatorInputNumber: true,
		semantic.OperatorInputText:   true,
		semantic.OperatorInputTruth:  true,
		semantic.OperatorInputDate:   true,
		semantic.OperatorInputAny:    true,
	}
	seenKinds := map[semantic.OperatorInput]bool{}
	for _, kind := range matrixInputKinds {
		seenKinds[kind.kind] = true
	}
	for kind := range knownKinds {
		if !seenKinds[kind] {
			t.Fatalf("the matrix does not cover the input kind %q", kind)
		}
	}
	seenPolicies := map[syntax.DecisionHitPolicy]bool{}
	for _, policy := range matrixPolicies {
		seenPolicies[policy.policy] = true
	}
	for _, policy := range []syntax.DecisionHitPolicy{syntax.DecisionHitPolicyUnique, syntax.DecisionHitPolicyFirst} {
		if !seenPolicies[policy] {
			t.Fatalf("the matrix does not cover the hit policy %q", policy)
		}
	}
}
