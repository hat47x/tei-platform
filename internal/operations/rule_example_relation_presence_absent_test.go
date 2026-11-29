package operations

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A row-set presence example states, per row, whether that row's item holds a
// value. Section 8.3 fixes the two words: `present` means the row holds one and
// `absent` means it holds none.
//
// The answers below are written from that table and from the shipped
// implementation's own definition ("every row of the relation holds a value"),
// not from running the check first.
func relationPresenceExampleWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order_line.code_present",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.item_code", Operator: "sales.holds",
				Relation: "sales.order.lines",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.holds", Symbol: "holds",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.holds", Implementation: "tei.presence.every-present"},
		},
	}
}

func relationPresenceExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	example := workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.item_code", Symbol: "itemCode", Text: true},
		},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order_line.code_present", Row: -1, Expect: expect,
		}},
	}
	for _, cell := range cells {
		example.Rows = append(example.Rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return example
}

// Every row states that it holds a value, so the rule holds.
func TestARowSetPresenceExampleReadsPresentAsAValue(t *testing.T) {
	loaded := relationPresenceExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		relationPresenceExample(syntax.RuleExampleSatisfied, "present", "present"),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the example was not read as every row holding a value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// One row states that it holds no value, so the rule does not hold. The word
// `absent` has to be read as "holds none": reading it as a value that is there
// would make this example pass, which states the opposite of what is written.
func TestARowSetPresenceExampleReadsAbsentAsNoValue(t *testing.T) {
	loaded := relationPresenceExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		relationPresenceExample(syntax.RuleExampleNotSatisfied, "present", "absent"),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the absent word was not read as no value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// The same example stated as satisfied is a mismatch: the rows say that one of
// them holds no value, so the rule does not hold.
func TestARowSetPresenceExampleRefusesAContradictedAnswer(t *testing.T) {
	loaded := relationPresenceExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		relationPresenceExample(syntax.RuleExampleSatisfied, "present", "absent"),
	}
	found := false
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			found = true
		}
	}
	if !found {
		t.Fatalf("an example stating satisfied over a row that holds no value was accepted")
	}
}
