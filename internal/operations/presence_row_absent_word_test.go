package operations

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A rule-set example states the rows of a relation, so a presence column's cell
// states whether that row holds a value: the word `present` for a row that holds
// one, the word `absent` for a row that holds none, and `not-fetched` for a row
// nobody read (decision section 8.3/8.6).
//
// The expectations below are written from section 8.3's two words, not from the
// reader. Measured on main before this change: the row-set reader had no case
// for `absent`, so its fallback read the word as "holds a value", which states
// the opposite of what the author wrote. The one-record reader was corrected in
// #6133; this file pins the row-set reader.
func presenceRowWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID: "sales.order.lines.every_code_present", Kind: semantic.ValidationOperator,
				Attribute: "sales.order_line.item_code", Operator: "sales.every_holds",
				Relation: "sales.order.lines",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.every_holds", Symbol: "every_holds",
				Input: semantic.OperatorInputPresence, InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.every_holds", Implementation: "tei.presence.every-present"},
		},
	}
}

// presenceRowExample states one presence cell per row and the one answer of the
// whole relation in the mark.
func presenceRowExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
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
			Rule: "sales.order.lines.every_code_present", Row: -1, Expect: expect,
		}},
	}
}

// Every row writes a value, so the presence question is answered "yes" for
// every row and the rule holds.
func TestAPresenceRowExampleReadsWrittenCellsAsValues(t *testing.T) {
	loaded := presenceRowWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleSatisfied, `"A-1"`, `"B-2"`),
	}
	requireNoRowExampleGap(t, loaded)
}

// A row whose cell states `absent` holds no value, so it is the counterexample
// the rule's `refutes on some rows` names and the rule does not hold. Reading
// the word as "holds a value" would answer satisfied, the opposite answer.
func TestAPresenceRowExampleReadsTheAbsentWordAsNoValue(t *testing.T) {
	loaded := presenceRowWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleNotSatisfied, `"A-1"`, semantic.OperatorCasePresenceAbsent),
	}
	requireNoRowExampleGap(t, loaded)
}

// An empty cell is a row that holds no value, written without a word. It is the
// same answer as `absent` and must not be read as a value that is there.
func TestAPresenceRowExampleReadsAnEmptyCellAsNoValue(t *testing.T) {
	loaded := presenceRowWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleNotSatisfied, `"A-1"`, ""),
	}
	requireNoRowExampleGap(t, loaded)
}

// A row nobody read is not a row that holds nothing, so the example cannot
// state the rule as held: the answer is undecided and the mark is refused.
func TestAPresenceRowExampleDoesNotReadTheNotReadWordAsNoValue(t *testing.T) {
	loaded := presenceRowWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowExample(syntax.RuleExampleSatisfied, `"A-1"`, semantic.RowCellNotFetched),
	}
	var found bool
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		found = true
	}
	if !found {
		t.Fatal("a row nobody read was read as a row that holds a value")
	}
}

// requireNoRowExampleGap fails when the example was not checked, or was answered
// differently from the mark.
func requireNoRowExampleGap(t *testing.T, loaded workspace.Result) {
	t.Helper()
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		switch diagnostic.Diagnostic.Code {
		case RuleExampleNotCheckedCode:
			t.Fatalf("the presence column was not read as presence: %s", diagnostic.Diagnostic.Message)
		case RuleExampleMismatchCode:
			t.Fatalf("the rule answered differently from the example: %s", diagnostic.Diagnostic.Message)
		}
	}
}
