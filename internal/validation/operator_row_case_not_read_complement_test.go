package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// Section 8 adds one check for the examples: an example that states it holds or
// does not hold while a cell was not read must agree with the example that fills
// that cell in. The row form states a whole relation, and the same contract
// applies to it (section 8.1).
func TestARowExampleWithAnUnreadCellMustAgreeWithTheFilledOne(t *testing.T) {
	valid := func() ir.World {
		return ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Operators: []semantic.Operator{{
				ID: "sales.every_at_most", Symbol: "every_at_most", Input: semantic.OperatorInputNumber,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
					{Name: "limit", Type: semantic.OperatorInputNumber},
				},
				RowCases: []semantic.OperatorRowCase{
					{
						// A row whose limit was not read, expected to hold.
						Rows:   []map[string]string{{"value": "2", "limit": semantic.RowCellNotFetched}},
						Answer: semantic.OperatorRowSatisfied,
					},
					{
						// The same row with the limit filled in, expected to hold.
						Rows:   []map[string]string{{"value": "2", "limit": "5"}},
						Answer: semantic.OperatorRowSatisfied,
					},
				},
			}},
		}}}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("a consistent row example pair was refused: %+v", diagnostics)
	}

	world := valid()
	world.Semantics[0].Operators[0].RowCases[1].Answer = semantic.OperatorRowNotSatisfied
	found := false
	for _, diagnostic := range Validate(world) {
		if diagnostic.Code != "SEMANTIC_OPERATOR_ROW_CASE_NOT_READ_DISAGREES" {
			continue
		}
		found = true
		if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.every_at_most" {
			t.Fatalf("subject=%v, want the operator: %s", diagnostic.Subject, diagnostic.Message)
		}
		if !strings.Contains(diagnostic.Message, "limit") {
			t.Fatalf("the refusal does not name the input that was not read: %s", diagnostic.Message)
		}
	}
	if !found {
		t.Fatal("SEMANTIC_OPERATOR_ROW_CASE_NOT_READ_DISAGREES was not reported for two disagreeing row examples")
	}
}

// A row example with no filled counterpart says nothing about which answer is
// right, and an example that states undecided is not a claim about the answer.
func TestARowExampleWithAnUnreadCellAloneOrUndecidedIsAccepted(t *testing.T) {
	base := func() ir.World {
		return ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Operators: []semantic.Operator{{
				ID: "sales.every_at_most", Symbol: "every_at_most", Input: semantic.OperatorInputNumber,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
					{Name: "limit", Type: semantic.OperatorInputNumber},
				},
			}},
		}}}
	}
	for _, tc := range []struct {
		name     string
		rowcases []semantic.OperatorRowCase
	}{
		{
			name: "only the unread example",
			rowcases: []semantic.OperatorRowCase{{
				Rows:   []map[string]string{{"value": "2", "limit": semantic.RowCellNotFetched}},
				Answer: semantic.OperatorRowSatisfied,
			}},
		},
		{
			name: "an undecided example beside the filled one",
			rowcases: []semantic.OperatorRowCase{
				{Rows: []map[string]string{{"value": "2", "limit": semantic.RowCellNotFetched}}, Answer: semantic.OperatorRowUndecided},
				{Rows: []map[string]string{{"value": "2", "limit": "5"}}, Answer: semantic.OperatorRowSatisfied},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := base()
			world.Semantics[0].Operators[0].RowCases = tc.rowcases
			if diagnostics := Validate(world); len(diagnostics) != 0 {
				t.Fatalf("an accepted row example was refused: %+v", diagnostics)
			}
		})
	}
}
