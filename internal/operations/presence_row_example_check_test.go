package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A row-set example of an operator whose input reads presence states the row's
// state with one of three words (section 8.6), and the example is checked
// against the row implementation the Workspace selected.
//
// The expectations are drawn from that table, not from the code: `absent` means
// the row holds no value, so a rule "every row holds a value" with one `absent`
// row does not hold; before #6133's fix the one-record reader answered `absent`
// as "a value is there", and the row-set reader had the same hole.

// presenceRowExampleWorld declares the row-scoped presence operator, the rule
// that asks it, the table's items, and selects the shipped implementation.
func presenceRowExampleWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order.lines.every_price_stated",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.unit_price", Operator: "sales.every_price_stated",
				Relation: "sales.order.lines",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.every_price_stated", Symbol: "every_price_stated",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.every_price_stated", Implementation: "tei.presence.every-present"},
		},
	}
}

// presenceRowExample states one row of the table per price cell, and one answer
// in the mark. A rule about the rows names no row number, which is the -1.
func presenceRowExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	example := workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.unit_price", Symbol: "unitPrice"},
		},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order.lines.every_price_stated", Row: -1, Expect: expect,
		}},
	}
	for _, cell := range cells {
		example.Rows = append(example.Rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return example
}

// Every row of the example holds a value, so the rule holds.
func TestAPresenceRowExampleIsCheckedAgainstTheRows(t *testing.T) {
	loaded := presenceRowExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleSatisfied, semantic.OperatorCasePresencePresent, semantic.OperatorCasePresencePresent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the example was not agreed: %s %s", diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// A row that says `absent` holds no value, and the contract states that a
// counterexample among the rows read is enough, so the rule does not hold.
// Before the fix, `absent` was read as a value that is there and the example
// below was reported as a mismatch.
func TestAPresenceRowExampleReadsAbsentAsNoValue(t *testing.T) {
	loaded := presenceRowExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleNotSatisfied, semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("absent was not read as no value: %s %s", diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// A row nobody read is not a row that holds no value, so an example that states
// `satisfied` is refused where the expectation is written and the answer is
// named as undecided.
func TestAPresenceRowExampleWithAnUnreadRowIsUndecided(t *testing.T) {
	loaded := presenceRowExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleSatisfied, semantic.OperatorCasePresencePresent, semantic.RowCellNotFetched),
	}
	var found bool
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		found = true
		if !strings.Contains(diagnostic.Diagnostic.Message, "undecided") {
			t.Fatalf("the answer is not undecided: %s", diagnostic.Diagnostic.Message)
		}
	}
	if !found {
		t.Fatal("a row nobody read was read as a row with a value")
	}
}

// The empty relation satisfies "every row holds a value": no row holds none.
func TestAPresenceRowExampleOfTheEmptyRelationIsSatisfied(t *testing.T) {
	loaded := presenceRowExampleWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleSatisfied),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the empty relation was not agreed: %s %s", diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}
