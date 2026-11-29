package operations

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// presenceRowsWorld is a row-scoped operator whose one input reads whether the
// order line holds a reason. Its implementation is the shipped
// `tei.presence.every-present`, so the check asks the same code the product
// asks.
func presenceRowsWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order.lines.every_reason_stated",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.reason",
				Operator:  "sales.every_stated",
				Relation:  "sales.order.lines",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.every_stated", Symbol: "every_stated",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.every_stated", Implementation: "tei.presence.every-present"},
		},
	}
}

// presenceRowsExample states one row per cell value and one answer in the mark.
func presenceRowsExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	example := workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.reason", Symbol: "reason", Text: true},
		},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order.lines.every_reason_stated", Row: -1, Expect: expect,
		}},
	}
	for _, cell := range cells {
		example.Rows = append(example.Rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return example
}

// The word `absent` states that the row holds no value, so the presence
// question is answered "no" for that row and the rule is refuted. Reading the
// word as a value that is there states the opposite of what the author wrote
// (decision sections 8.3 and 8.6).
func TestARowScopedPresenceExampleReadsTheAbsentWordAsNoValue(t *testing.T) {
	loaded := presenceRowsWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowsExample(syntax.RuleExampleNotSatisfied,
			semantic.OperatorCasePresencePresent,
			semantic.OperatorCasePresenceAbsent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the absent row was not read as no value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// Every row states `present`, so the rule holds.
func TestARowScopedPresenceExampleReadsPresentRows(t *testing.T) {
	loaded := presenceRowsWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowsExample(syntax.RuleExampleSatisfied,
			semantic.OperatorCasePresencePresent,
			semantic.OperatorCasePresencePresent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("present rows were not read as values: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}
