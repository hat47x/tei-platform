package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A row-set example states rows of the relation, so a presence column's cell
// states whether that row's attribute holds a value: `present` says it holds one
// and `absent` says it holds none (section 8.3 and 8.6). The word `absent` has
// to be read as "no value" before the fallback, or it would be answered as a
// value that is there, which states the opposite of what the author wrote.
//
// This is the same hole #6133 fixed in the one-record reader, still open in the
// row-set reader. The expectations below are read from the operator's own
// meaning: every row holds a value is refuted by a row that holds none.
func rowSetPresenceWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order.lines.every_line_holds",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.item_code", Operator: "sales.all_hold",
				Relation: "sales.order.lines",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.all_hold", Symbol: "all_hold",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.all_hold", Implementation: "tei.presence.every-present"},
		},
	}
}

// rowSetPresenceExample writes one presence column with the given cells and the
// answer the example states about the rows.
func rowSetPresenceExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	example := workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.item_code", Symbol: "itemCode", Text: true},
		},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order.lines.every_line_holds", Row: -1, Expect: expect,
		}},
	}
	for _, cell := range cells {
		example.Rows = append(example.Rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return example
}

// The word `absent` states that the row holds no value, so a table that writes it
// and states not-satisfied is consistent with the operator's meaning.
func TestARowSetPresenceExampleReadsTheAbsentWordAsNoValue(t *testing.T) {
	loaded := rowSetPresenceWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		rowSetPresenceExample(syntax.RuleExampleNotSatisfied,
			semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the absent word was not read as no value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// A table whose rows all write `present` satisfies the operator, which pins that
// the fix above did not turn every written cell into "no value".
func TestARowSetPresenceExampleReadsThePresentWordAsAValue(t *testing.T) {
	loaded := rowSetPresenceWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		rowSetPresenceExample(syntax.RuleExampleSatisfied,
			semantic.OperatorCasePresencePresent, semantic.OperatorCasePresencePresent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("the present word was not read as a value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// A row nobody read leaves the question open, so a table that states satisfied
// over a `not-fetched` row is refused with undecided, not answered from a value
// nobody looked at.
func TestARowSetPresenceExampleDoesNotReadTheNotReadWordAsAValue(t *testing.T) {
	loaded := rowSetPresenceWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		rowSetPresenceExample(syntax.RuleExampleSatisfied,
			semantic.OperatorCasePresencePresent, semantic.RowCellNotFetched),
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
		t.Fatal("a row nobody read was read as a value the row holds")
	}
}
