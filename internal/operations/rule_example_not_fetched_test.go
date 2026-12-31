package operations

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// The world and the example are built the way this package's own tests build
// them: the rule reads one number and the shipped implementation decides it.
func notFetchedWorld() workspace.Result {
	return workspace.Result{
		World: ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Validations: []semantic.Validation{{
				ID:        "sales.order_line.quantity_non_negative",
				Kind:      semantic.ValidationOperator,
				Attribute: "sales.order_line.quantity", Operator: "sales.non_negative",
			}},
			Operators: []semantic.Operator{{
				ID: "sales.non_negative", Symbol: "non_negative",
				Input: semantic.OperatorInputNumber, InputName: "value",
			}},
		}}},
		OperatorImplementations: []workspace.OperatorImplementationSelection{
			{Operator: "sales.non_negative", Implementation: "tei.number.non-negative"},
		},
		RuleExamples: []workspace.RuleExample{{
			File: "semantic/sales/examples.tei.md", Data: "sales.order_line",
			Items: []workspace.RuleExampleItem{
				{Attribute: "sales.order_line.quantity", Symbol: "quantity", Numeric: true},
			},
			Rows: [][]workspace.RuleExampleCell{{{Text: "not-fetched"}}},
			Expectations: []workspace.RuleExampleExpectation{{
				Rule: "sales.order_line.quantity_non_negative", Row: 0,
				Expect: syntax.RuleExampleUndecided,
			}},
		}},
	}
}

// nonNegativeImplementation is the shipped implementation of the operator the
// rule reads, so the check asks the same code the product asks.
func nonNegativeImplementation() []validationeval.NamedImplementation {
	for _, available := range validationeval.BuiltinImplementations() {
		if available.ID != "tei.number.non-negative" {
			continue
		}
		return []validationeval.NamedImplementation{available}
	}
	return nil
}

// A rule example's item cell may write the word for "not read", and section 8.3
// says that writing does not depend on the type. The check then reads the cell as
// the state the word states, so the rule is asked about it and answers undecided
// rather than being unable to evaluate.
//
// The expectations are drawn from that section's table, not from the code.
func TestARuleExampleWithANotReadItemCellIsChecked(t *testing.T) {
	got := CheckRuleExamples(notFetchedWorld(), nonNegativeImplementation())
	for _, diagnostic := range got {
		if diagnostic.Diagnostic.Code == "RULE_EXAMPLE_NOT_CHECKED" {
			t.Fatalf("the rule was not asked about the example: %s", diagnostic.Diagnostic.Message)
		}
		if diagnostic.Diagnostic.Code == "RULE_EXAMPLE_MISMATCH" {
			t.Fatalf("the rule answered differently from the example: %s", diagnostic.Diagnostic.Message)
		}
	}
}

// The same example expecting satisfied disagrees with the rule, because a value
// nobody read is not a number above zero. The check reports where the
// expectation is written, which is the place to repair.
func TestARuleExampleWithANotReadItemCellDoesNotAnswerSatisfied(t *testing.T) {
	loaded := notFetchedWorld()
	loaded.RuleExamples[0].Expectations[0].Expect = syntax.RuleExampleSatisfied

	var found bool
	for _, diagnostic := range CheckRuleExamples(loaded, nonNegativeImplementation()) {
		if diagnostic.Diagnostic.Code != "RULE_EXAMPLE_MISMATCH" {
			continue
		}
		found = true
		if !strings.Contains(diagnostic.Diagnostic.Message, "undecided") {
			t.Fatalf("the answer is not undecided: %s", diagnostic.Diagnostic.Message)
		}
	}
	if !found {
		t.Fatal("a not-read cell was read as a number above zero")
	}
}

// A rule over all the rows reads the word the same way: it is a value nobody
// read, never a key two rows share and never a day. The expected answers are
// written from the rules: an unread row leaves the rule undecided unless the
// rows that were read already break it.
func TestARuleOverAllTheRowsReadsTheNotReadWordAsUnread(t *testing.T) {
	const april, may = "2026-04-01 2026-04-30", "2026-05-01 2026-05-31"
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "org",
		Validations: []semantic.Validation{
			{ID: "org.person_unique", Kind: semantic.ValidationRelationUnique,
				Attribute: "org.member.person", Relation: "org.dept.members"},
			{ID: "org.seat_unique", Kind: semantic.ValidationRelationUnique,
				Attribute: "org.member.seat", Relation: "org.dept.members"},
			{ID: "org.no_overlap", Kind: semantic.ValidationNoOverlap, Attribute: "org.member.starts",
				Compared: "org.member.ends", Relation: "org.dept.members", GroupBy: "org.member.person"},
		},
	}}}
	for _, c := range []struct {
		name, rule string
		rows       []string // person seat starts ends
		want       syntax.RuleExampleExpect
	}{
		{"one text key unread", "org.person_unique", []string{"A 1 " + april, "not-fetched 2 " + april}, syntax.RuleExampleUndecided},
		{"two text keys unread are not one key", "org.person_unique", []string{"not-fetched 1 " + april, "not-fetched 2 " + april}, syntax.RuleExampleUndecided},
		{"a repeated key decides beside an unread one", "org.person_unique", []string{"A 1 " + april, "A 2 " + april, "not-fetched 3 " + april}, syntax.RuleExampleNotSatisfied},
		{"one number key unread", "org.seat_unique", []string{"A 1 " + april, "B not-fetched " + april}, syntax.RuleExampleUndecided},
		{"first day unread", "org.no_overlap", []string{"A 1 not-fetched 2026-04-30", "A 2 " + april}, syntax.RuleExampleUndecided},
		{"last day unread", "org.no_overlap", []string{"A 1 2026-04-01 not-fetched", "A 2 " + may}, syntax.RuleExampleUndecided},
		{"one group unread", "org.no_overlap", []string{"A 1 " + april, "not-fetched 2 " + april}, syntax.RuleExampleUndecided},
		{"two groups unread are not one group", "org.no_overlap", []string{"not-fetched 1 " + april, "not-fetched 2 " + april}, syntax.RuleExampleUndecided},
		{"an overlap decides beside an unread group", "org.no_overlap", []string{"A 1 " + april, "A 2 " + april, "not-fetched 3 " + may}, syntax.RuleExampleNotSatisfied},
	} {
		t.Run(c.name, func(t *testing.T) {
			example := workspace.RuleExample{
				File: "semantic/org/examples.tei.md", Data: "org.member",
				Items: []workspace.RuleExampleItem{
					{Attribute: "org.member.person", Symbol: "person"},
					{Attribute: "org.member.seat", Symbol: "seat", Numeric: true},
					{Attribute: "org.member.starts", Symbol: "starts", Date: true},
					{Attribute: "org.member.ends", Symbol: "ends", Date: true},
				},
				Expectations: []workspace.RuleExampleExpectation{{Rule: core.CanonicalID(c.rule), Row: -1, Expect: c.want}},
			}
			for _, row := range c.rows {
				var cells []workspace.RuleExampleCell
				for _, text := range strings.Fields(row) {
					cells = append(cells, workspace.RuleExampleCell{Text: text})
				}
				example.Rows = append(example.Rows, cells)
			}
			for _, found := range CheckRuleExamples(workspace.Result{World: world, RuleExamples: []workspace.RuleExample{example}}, nil) {
				t.Errorf("%s: %s", found.Diagnostic.Code, found.Diagnostic.Message)
			}
		})
	}
}
