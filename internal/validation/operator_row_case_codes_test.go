package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// Row examples arrive in the meaning from the table reader; they can also arrive
// as JSON, where the reader's checks did not run. The checks a statement needs
// are made where the declaration and every example are in hand.
func TestSemanticOperatorRowCaseCodesAreProduced(t *testing.T) {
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
					{Rows: []map[string]string{{"value": "2", "limit": "5"}}, Answer: semantic.OperatorRowSatisfied},
					{Rows: []map[string]string{{"value": "10", "limit": "5"}}, Answer: semantic.OperatorRowNotSatisfied},
				},
			}},
		}}}
	}
	if diagnostics := Validate(valid()); len(diagnostics) != 0 {
		t.Fatalf("a correct row example pair was refused: %+v", diagnostics)
	}

	cases := []struct {
		name   string
		mutate func(w *ir.World)
		want   string
	}{
		{"an example states no answer", func(w *ir.World) {
			w.Semantics[0].Operators[0].RowCases[0].Answer = ""
		}, "INVALID_SEMANTIC_OPERATOR_ROW_CASE"},
		{"a row states no value for a declared input", func(w *ir.World) {
			w.Semantics[0].Operators[0].RowCases[0].Rows = []map[string]string{{"value": "2"}}
		}, "INVALID_SEMANTIC_OPERATOR_ROW_CASE"},
		{"a cell is written as another type", func(w *ir.World) {
			w.Semantics[0].Operators[0].RowCases[0].Rows = []map[string]string{{"value": "2026-04-01", "limit": "5"}}
		}, "INVALID_SEMANTIC_OPERATOR_ROW_CASE"},
		{"two examples state the same rows", func(w *ir.World) {
			w.Semantics[0].Operators[0].RowCases[1].Rows = []map[string]string{{"value": "2", "limit": "5"}}
		}, "DUPLICATE_SEMANTIC_OPERATOR_ROW_CASE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := valid()
			tc.mutate(&world)
			found := false
			for _, diagnostic := range Validate(world) {
				if diagnostic.Code != tc.want {
					continue
				}
				found = true
				if diagnostic.Subject == nil || diagnostic.Subject.ID != "sales.every_at_most" {
					t.Fatalf("subject=%v, want the operator: %s", diagnostic.Subject, diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("%s was not reported", tc.want)
			}
		})
	}
}

// A one-record operator has no row example form, and the two forms cannot state
// the same operator (section 8.1).
func TestSemanticOperatorRowCaseFormIsRefusedWhereItDoesNotBelong(t *testing.T) {
	oneRecord := semantic.Operator{
		ID: "sales.at_most", Symbol: "at_most", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "limit", Type: semantic.OperatorInputNumber},
		},
		RowCases: []semantic.OperatorRowCase{
			{Rows: []map[string]string{{"value": "2", "limit": "5"}}, Answer: semantic.OperatorRowSatisfied},
		},
	}
	world := ir.World{Semantics: []semantic.Namespace{{ID: "sales", Operators: []semantic.Operator{oneRecord}}}}
	diagnostics := Validate(world)
	found := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == "INVALID_SEMANTIC_OPERATOR_ROW_CASE" && strings.Contains(diagnostic.Message, "no input read over all rows") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a row example on a one-record operator was accepted: %+v", diagnostics)
	}
}

// An empty relation is stated by the table reader's `over no rows` clause, which
// the meaning records as an empty Rows; the meaning alone accepts it (section 8.2).
func TestSemanticOperatorRowCaseAcceptsTheEmptyRelation(t *testing.T) {
	world := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.every_at_most", Symbol: "every_at_most", Input: semantic.OperatorInputNumber,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
				{Name: "limit", Type: semantic.OperatorInputNumber},
			},
			RowCases: []semantic.OperatorRowCase{{Rows: nil, Answer: semantic.OperatorRowSatisfied}},
		}},
	}}}
	if diagnostics := Validate(world); len(diagnostics) != 0 {
		t.Fatalf("an empty relation example was refused: %+v", diagnostics)
	}
}
