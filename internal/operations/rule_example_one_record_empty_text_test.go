package operations

import (
	"strings"
	"testing"

	"tei/internal/syntax"
	"tei/internal/workspace"
)

// An empty cell and the cell `""` are different states (decision section 8.3):
// the empty cell is a record that holds no text, and `""` is a text of length
// zero. §8.6 says the one-record form reads them apart, and the reader in
// `exampleSource.ReadText` does: an empty cell is ValueNull, `""` is a value.
//
// The typed-item tests beside this one write `"A-100"` and a number; neither
// states what those two shapes mean when a rule reads the cell as a text.

// oneTextItemExample states one text column of one record, so the rule
// `sales.order.external_same` reads the cell twice (its value and its other).
func oneTextItemExample(expect syntax.RuleExampleExpect, cell string) workspace.RuleExample {
	return workspace.RuleExample{
		File: "semantic/sales/examples.tei.md", Data: "sales.order",
		Items: []workspace.RuleExampleItem{
			{Attribute: "sales.order.external_id", Symbol: "externalId", Text: true},
		},
		Rows: [][]workspace.RuleExampleCell{{{Text: cell}}},
		Expectations: []workspace.RuleExampleExpectation{{
			Rule: "sales.order.external_same", Row: 0, Expect: expect,
		}},
	}
}

// `""` is a text of length zero, so the rule comparing the cell with itself is
// satisfied: the value and the other are the same empty text.
func TestAOneRecordEmptyQuotedTextIsAValueOfLengthZero(t *testing.T) {
	loaded := typedItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		oneTextItemExample(syntax.RuleExampleSatisfied, `""`),
	}
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code == RuleExampleNotCheckedCode {
			t.Fatalf("an empty quoted text was not read: %s", diagnostic.Diagnostic.Message)
		}
		if diagnostic.Diagnostic.Code == RuleExampleMismatchCode {
			t.Fatalf("an empty quoted text answered differently: %s", diagnostic.Diagnostic.Message)
		}
	}
}

// An empty cell is a record that holds no text, so the rule is undecided with
// the reason that names the missing value (value-null), not the empty text.
//
// The expectation says satisfied, which makes the check report the reason it
// reached; an undecided expectation alone would not tell an empty cell from a
// cell nobody read.
func TestAOneRecordEmptyTextCellStatesANullText(t *testing.T) {
	loaded := typedItemWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		oneTextItemExample(syntax.RuleExampleSatisfied, ""),
	}
	var reasons []string
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleMismatchCode {
			continue
		}
		reasons = append(reasons, diagnostic.Diagnostic.Message)
	}
	if len(reasons) == 0 {
		t.Fatal("an empty text cell was answered as a satisfied rule: it was read as the empty text")
	}
	for _, message := range reasons {
		if strings.Contains(message, "not-fetched") {
			t.Fatalf("an empty text cell was read as an unread row: %s", message)
		}
	}
}

// The empty text and the empty cell are the same answer only if the reader
// reads them as one state. The two examples above cannot both hold if that
// happened, so state them together: `""` satisfied and the empty cell not.
func TestAOneRecordReadsTheEmptyTextAndTheEmptyCellApart(t *testing.T) {
	quoted := typedItemWorld()
	quoted.RuleExamples = []workspace.RuleExample{
		oneTextItemExample(syntax.RuleExampleSatisfied, `""`),
	}
	empty := typedItemWorld()
	empty.RuleExamples = []workspace.RuleExample{
		oneTextItemExample(syntax.RuleExampleSatisfied, ""),
	}
	var quotedCodes, emptyCodes []string
	for _, diagnostic := range CheckRuleExamples(quoted, shippedImplementations()) {
		quotedCodes = append(quotedCodes, diagnostic.Diagnostic.Code)
	}
	for _, diagnostic := range CheckRuleExamples(empty, shippedImplementations()) {
		emptyCodes = append(emptyCodes, diagnostic.Diagnostic.Code)
	}
	if len(quotedCodes) != 0 {
		t.Fatalf("the empty quoted text did not satisfy the rule: %v", quotedCodes)
	}
	if len(emptyCodes) == 0 {
		t.Fatal("an empty cell satisfied the same rule as the empty text, so the two states were read as one")
	}
}
