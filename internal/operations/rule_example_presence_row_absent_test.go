package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A row-set example states records, so an item's cell states its value: a written
// cell is a value the record holds, an empty cell is a record that holds nothing,
// and the word for "not read" is that state. A presence cell may also state the
// two words section 8.3 fixes for an operator's own example table, and those
// words must be read as what they say rather than as "a value is there".
//
// The one-record reader was fixed for the same gap (#6133); this pins the row
// form, because `absent` was read as `present` there too.
func presenceRowItemWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID: "sales.order_line.all_codes_present", Kind: semantic.ValidationOperator,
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

func presenceRowItemExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	rows := make([][]workspace.RuleExampleCell, 0, len(cells))
	for _, cell := range cells {
		rows = append(rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.item_code", Symbol: "itemCode", Text: true},
		},
		Rows: rows,
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order_line.all_codes_present", Row: -1, Expect: expect,
		}},
	}
}

// The word `absent` states that a row holds no value, so a rule that requires
// every row to hold one is refuted by it.
func TestAPresenceRowRuleReadsTheAbsentWordAsNoValue(t *testing.T) {
	loaded := presenceRowItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowItemExample(syntax.RuleExampleNotSatisfied, `"A-1"`, semantic.OperatorCasePresenceAbsent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("an absent row was not read as no value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// Reading `absent` as "a value is there" is exactly the mistake this pins: the
// opposite expectation must be refused where the author wrote it.
func TestAPresenceRowRuleRefusesTheOppositeOfTheAbsentWord(t *testing.T) {
	loaded := presenceRowItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowItemExample(syntax.RuleExampleSatisfied, `"A-1"`, semantic.OperatorCasePresenceAbsent),
	}
	var found bool
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		found = true
	}
	if !found {
		t.Fatal("an absent row was read as a value that is there")
	}
}

// A row nobody read is not an answer, so the example states undecided and an
// expectation of satisfied is refused with that reason.
func TestAPresenceRowRuleKeepsTheUnreadWord(t *testing.T) {
	loaded := presenceRowItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowItemExample(syntax.RuleExampleSatisfied, `"A-1"`, "not-fetched"),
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
		t.Fatal("a row nobody read was read as a value the record holds")
	}
}
