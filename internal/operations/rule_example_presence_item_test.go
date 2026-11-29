package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// A rule example states records, so an item's cell states its value: any
// written cell is a value the record holds, an empty cell is a record that holds
// nothing, and the word for "not read" is that state (section 8.3).
//
// A rule whose operator asks whether the attribute holds a value is answered from
// those three states. The word `not-fetched` therefore has to be read as "nobody
// read it" rather than as a value that is there: reading it as present answers
// the presence question from a value nobody looked at.
func presenceItemWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID: "sales.order_line.code_present", Kind: semantic.ValidationOperator,
				Attribute: "sales.order_line.item_code", Operator: "sales.holds",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.holds", Symbol: "holds",
				Input: semantic.OperatorInputPresence, InputName: "value",
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.holds", Implementation: "tei.presence.is-present"},
		},
	}
}

func presenceItemExample(expect syntax.RuleExampleExpect, cell string) workspace.RuleExample {
	return workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.item_code", Symbol: "itemCode", Text: true},
		},
		Rows: [][]workspace.RuleExampleCell{{{Text: cell}}},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order_line.code_present", Row: 0, Expect: expect,
		}},
	}
}

// A record that writes a value holds one, so the presence question is answered
// "yes".
func TestAPresenceRuleReadsAWrittenCellAsAValue(t *testing.T) {
	loaded := presenceItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceItemExample(syntax.RuleExampleSatisfied, `"A-1"`),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("a written cell was not read as a value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// A record that writes no value holds none, so the presence question is
// answered "no" and the rule is decided rather than left undecided.
func TestAPresenceRuleReadsAnEmptyCellAsNoValue(t *testing.T) {
	loaded := presenceItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceItemExample(syntax.RuleExampleNotSatisfied, ""),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != "" {
			t.Fatalf("an empty cell was not read as no value: %s %s",
				diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
		}
	}
}

// The word `not-fetched` states that nobody read the row, so the presence
// question has no answer: the example states undecided, and a table that states
// satisfied is refused where the expectation is written.
func TestAPresenceRuleDoesNotReadTheNotReadWordAsAValue(t *testing.T) {
	loaded := presenceItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceItemExample(syntax.RuleExampleSatisfied, "not-fetched"),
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

// A rule whose operator asks, of every row of a relation, whether that row holds
// a value. The row-set example states the rows as columns of one Data, so a
// presence cell states whether that record holds a value.
func presenceRowItemWorld() workspace.Result {
	namespace := semantic.Namespace{
		ID: "sales",
		Validations: []semantic.Validation{
			{
				ID:        "sales.order_line.code_present_every_row",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.item_code",
				Operator:  "sales.all_hold",
				Relation:  "sales.order.lines",
			},
		},
		Operators: []semantic.Operator{
			{
				ID:        "sales.all_hold",
				Symbol:    "all_hold",
				Input:     semantic.OperatorInputPresence,
				InputName: "value",
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true},
				},
				RefutesOnSomeRows: true,
			},
		},
	}
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{namespace}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.all_hold", Implementation: "tei.presence.every-present"},
		},
	}
}

func presenceRowItemExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
	example := workspace.RuleExample{
		File: "semantic/sales/examples.tei.md",
		Data: "sales.order_line",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order_line.item_code", Symbol: "itemCode", Text: true},
		},
		Expectations: []workspace.RuleExampleExpectation{
			{
				Rule:   "sales.order_line.code_present_every_row",
				Row:    -1,
				Expect: expect,
			},
		},
	}
	for _, cell := range cells {
		example.Rows = append(example.Rows, []workspace.RuleExampleCell{{Text: cell}})
	}
	return example
}

// A row-set rule example whose presence cell says `absent` states that the row
// holds no value, so the presence question about that row is answered "no".
// Reading the word as a value that is there would answer the opposite of what
// the author wrote (decision section 8.3 fixes the two words; section 8.6 fixes
// their use in a row-set example).
//
// The expectation is drawn from that: one row holds a value and one holds none,
// so "every row holds a value" does not hold.
func TestAPresenceRowRuleReadsTheAbsentWordAsNoValue(t *testing.T) {
	loaded := presenceRowItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowItemExample(syntax.RuleExampleNotSatisfied, semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleNotCheckedCode {
			t.Fatalf("the rule was not asked about the rows: %s", diagnostic.Diagnostic.Message)
		}
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			t.Fatalf("the absent word was not read as no value: %s", diagnostic.Diagnostic.Message)
		}
	}
}

// The same rows with the expectation flipped must be refused: the word `absent`
// cannot answer "every row holds a value".
func TestAPresenceRowRuleRefusesSatisfiedWithAnAbsentRow(t *testing.T) {
	loaded := presenceRowItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		presenceRowItemExample(syntax.RuleExampleSatisfied, semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent),
	}
	found := false
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			found = true
		}
	}
	if !found {
		t.Fatal("a row example that says a row holds no value was accepted as satisfied")
	}
}
