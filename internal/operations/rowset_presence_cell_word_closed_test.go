package operations

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// Section 8.6 closes the words a row-set presence cell states: `present`,
// `absent`, and the word for "not read". A cell that writes anything else is a
// cell the author got wrong, and reading it as "the record holds a value" would
// answer the presence question yes for a row the example states differently.
//
// The reader used to let every written cell fall through to "a value is there".
// Measured on main: a cell that wrote `presnt` — a typo of the word that means
// "the record holds a value" — was answered as a value that is there, so an
// example stating not-satisfied over it was accepted.
//
// The expectations are read from section 8.6's three words and from the
// operator's own meaning, not from the reader.
func closedPresenceRowWorld() workspace.Result {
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

func closedPresenceRowExample(expect syntax.RuleExampleExpect, cells ...string) workspace.RuleExample {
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

// A cell that writes a word the three words do not include is refused, naming
// the three words its column may state.
func TestARowSetPresenceCellOutsideTheThreeWordsIsRefused(t *testing.T) {
	loaded := closedPresenceRowWorld()
	loaded.RuleExamples = []workspace.RuleExample{
		closedPresenceRowExample(syntax.RuleExampleNotSatisfied,
			semantic.OperatorCasePresencePresent, "presnt"),
	}
	var found bool
	for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
		if diagnostic.Diagnostic.Code != RuleExampleNotCheckedCode {
			continue
		}
		found = true
		for _, want := range []string{"presnt", semantic.OperatorCasePresencePresent,
			semantic.OperatorCasePresenceAbsent, semantic.RowCellNotFetched} {
			if !strings.Contains(diagnostic.Diagnostic.Message, want) {
				t.Fatalf("the refusal does not name %q: %s", want, diagnostic.Diagnostic.Message)
			}
		}
	}
	if !found {
		t.Fatal("a cell outside the three presence words was read as a value that is there")
	}
}

// The three words the section states are still read: present and absent as the
// two answers, and the word for "not read" as the state nobody read.
func TestARowSetPresenceCellInTheThreeWordsIsRead(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rows   []string
		expect syntax.RuleExampleExpect
	}{
		{
			name:   "every row holds a value",
			rows:   []string{semantic.OperatorCasePresencePresent, semantic.OperatorCasePresencePresent},
			expect: syntax.RuleExampleSatisfied,
		},
		{
			name:   "one row holds no value",
			rows:   []string{semantic.OperatorCasePresencePresent, semantic.OperatorCasePresenceAbsent},
			expect: syntax.RuleExampleNotSatisfied,
		},
		{
			name:   "one row nobody read",
			rows:   []string{semantic.OperatorCasePresencePresent, semantic.RowCellNotFetched},
			expect: syntax.RuleExampleUndecided,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loaded := closedPresenceRowWorld()
			loaded.RuleExamples = []workspace.RuleExample{
				closedPresenceRowExample(tc.expect, tc.rows...),
			}
			for _, diagnostic := range CheckRuleExamples(loaded, shippedImplementations()) {
				if diagnostic.Diagnostic.Code != "" {
					t.Fatalf("the three words were refused or contradicted: %s %s",
						diagnostic.Diagnostic.Code, diagnostic.Diagnostic.Message)
				}
			}
		})
	}
}
