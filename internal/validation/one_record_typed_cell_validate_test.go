package validation

import (
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// The one-record form of an example table writes each cell in the spelling
// section 8.3 fixes for the input's type. The row-set form already read them;
// this pins the same reading on the validate path, so a date cell is accepted
// there rather than refused as a decimal.
func TestAOneRecordExampleCellIsReadInItsDeclaredType(t *testing.T) {
	cases := []struct {
		name  string
		input semantic.OperatorInput
		cell  string
	}{
		{"number", semantic.OperatorInputNumber, "100"},
		{"date", semantic.OperatorInputDate, "2026-04-01"},
		{"text", semantic.OperatorInputText, `"A-100"`},
		{"truth", semantic.OperatorInputTruth, "true"},
		{"any", semantic.OperatorInputAny, "100"},
		{"any text", semantic.OperatorInputAny, `"100"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := ir.World{Semantics: []semantic.Namespace{{
				ID: "sales",
				Operators: []semantic.Operator{{
					ID: "sales.op", Symbol: "op",
					Input: tc.input, InputName: "value",
					Cases: []semantic.OperatorCase{{Value: tc.cell}},
				}},
			}}}
			for _, d := range validateSemanticBusinessValidations(w) {
				if d.Code == "INVALID_SEMANTIC_OPERATOR_CASE" {
					t.Fatalf("a %s cell written as section 8.3 fixes it was refused: %s", tc.name, d.Message)
				}
			}
		})
	}
}

// A cell that no type reads is still refused on the validate path.
func TestAOneRecordExampleCellOfNoTypeIsRefused(t *testing.T) {
	w := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.op", Symbol: "op",
			Input: semantic.OperatorInputDate, InputName: "value",
			Cases: []semantic.OperatorCase{{Value: `"not a date"`}},
		}},
	}}}
	refused := false
	for _, d := range validateSemanticBusinessValidations(w) {
		if d.Code == "INVALID_SEMANTIC_OPERATOR_CASE" {
			refused = true
		}
	}
	if !refused {
		t.Fatal("a cell that is not a day was not refused")
	}
}
