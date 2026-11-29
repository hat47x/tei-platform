package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// dayItemWorld is a one-record operator whose two inputs are calendar days. Its
// implementation is `tei.day.not-before`, so the check asks the shipped code.
func dayItemWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order_line.shipped_not_before",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.shipped_on",
				Operator:  "sales.not_before",
				Inputs: []semantic.ValidationInputAssignment{
					{Name: "deadline", Value: "sales.order_line.promised_on"},
				},
			}},
			Operators: []semantic.Operator{{
				ID: "sales.not_before", Symbol: "not_before",
				Input: semantic.OperatorInputDate, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputDate},
					{Name: "deadline", Type: semantic.OperatorInputDate},
				},
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.not_before", Implementation: "tei.day.not-before"},
		},
	}
}

// dayItemExample states two day columns of one record and one answer.
func dayItemExample(expect syntax.RuleExampleExpect, shippedOn, promisedOn string) workspace.RuleExample {
	return workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.shipped_on", Symbol: "shippedOn", Date: true},
			{Attribute: "sales.order_line.promised_on", Symbol: "promisedOn", Date: true},
		},
		Rows: [][]workspace.RuleExampleCell{{{Text: shippedOn}, {Text: promisedOn}}},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order_line.shipped_not_before", Row: 0, Expect: expect,
		}},
	}
}

// A one-record example whose item is a calendar day is read as that day, and the
// shipped implementation decides it. Before this, the one-record form's day
// column was only exercised by the row-scoped examples; the single-record shape
// had no test of its own, so a regression that read a day as a decimal would not
// have been caught here.
func TestAOneRecordDayItemIsReadAsADay(t *testing.T) {
	loaded := dayItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		dayItemExample(syntax.RuleExampleSatisfied, "2026-04-05", "2026-04-01"),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleNotCheckedCode {
			t.Fatalf("the day item was not read: %s", diagnostic.Diagnostic.Message)
		}
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			t.Fatalf("the day item answered differently: %s", diagnostic.Diagnostic.Message)
		}
	}
}

// The day before its deadline does not satisfy the rule, so the example has to
// state not-satisfied. This is the counterexample the shipped implementation
// finds, not a reading of the cell as a decimal.
func TestAOneRecordDayItemBeforeItsDeadlineIsNotSatisfied(t *testing.T) {
	loaded := dayItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		dayItemExample(syntax.RuleExampleNotSatisfied, "2026-03-31", "2026-04-01"),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleNotCheckedCode {
			t.Fatalf("the day item was not read: %s", diagnostic.Diagnostic.Message)
		}
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			t.Fatalf("the day item answered differently: %s", diagnostic.Diagnostic.Message)
		}
	}
}

// A cell that is not a day is refused at the item's position, so an author who
// writes a decimal in a day column is told which item is wrong.
func TestAOneRecordDayItemRefusesACellOfAnotherType(t *testing.T) {
	loaded := dayItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		dayItemExample(syntax.RuleExampleSatisfied, "2026-04-05", "100"),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if strings.Contains(diagnostic.Diagnostic.Message, `"100" is not a calendar date`) {
			return
		}
	}
	t.Fatal("a decimal in a day column was not refused as a day")
}
