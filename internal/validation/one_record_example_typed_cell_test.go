package validation

import (
	"strings"
	"testing"

	"tei/internal/ir"
	"tei/internal/semantic"
)

// Section 8.3 fixes how each type's cell is written in the one-record form of
// the example table (`cases of <operator>` with an `expect` column): a decimal,
// YYYY-MM-DD, a text in double quotes, and the word true or false, with `any`
// accepting whichever of those a cell states. `internal/syntax` pins that the
// authoring layer carries such a cell; this file pins the other half — the
// validator accepts the cell for the input's type and refuses a cell of another
// type, naming the input and what it had to be written as.
//
// The expectations are written from section 8.3's table, not from the code.
//
// oneRecordExampleOperator states one operator of the given input type with one
// example whose one cell is written.
func oneRecordExampleOperator(input semantic.OperatorInput, cell string) ir.World {
	return ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.example", Symbol: "example",
			Input: input,
			Cases: []semantic.OperatorCase{{
				Inputs: map[string]string{"value": cell}, Satisfied: true,
			}},
		}},
	}}}
}

// A cell written in another type's spelling is refused: the reader reads
// each type's spelling, so a cell of the wrong kind is not accepted for an input.
func TestAOneRecordExampleCellOfAnotherTypeIsRefused(t *testing.T) {
	for _, tc := range []struct {
		input semantic.OperatorInput
		cell  string
	}{
		// A date is not a decimal, and a decimal is not a date.
		{semantic.OperatorInputNumber, "2026-04-01"},
		{semantic.OperatorInputDate, "100"},
		// A text states its type with quotes.
		{semantic.OperatorInputText, "A-100"},
		{semantic.OperatorInputText, "2026-04-01"},
		// A truth is the word true or false, not a decimal.
		{semantic.OperatorInputTruth, "1"},
		{semantic.OperatorInputTruth, "yes"},
	} {
		t.Run(string(tc.input)+" "+tc.cell, func(t *testing.T) {
			var found bool
			for _, diagnostic := range Validate(oneRecordExampleOperator(tc.input, tc.cell)) {
				if diagnostic.Code != "INVALID_SEMANTIC_OPERATOR_CASE" {
					continue
				}
				found = true
				// The refusal names the input and the type it had to be written
				// as, so the author can find the cell.
				if !strings.Contains(diagnostic.Message, `"value"`) {
					t.Fatalf("the finding does not name the input: %q", diagnostic.Message)
				}
			}
			if !found {
				t.Fatalf("the cell %q of a %s input was accepted", tc.cell, tc.input)
			}
		})
	}
}

// The word for "not read" is a cell of every type (section 8.3), so it stays
// accepted for a typed input as it always was for a number.
func TestAOneRecordExampleCellOfAnyTypeMayStateNotRead(t *testing.T) {
	for _, input := range []semantic.OperatorInput{
		semantic.OperatorInputNumber, semantic.OperatorInputDate,
		semantic.OperatorInputText, semantic.OperatorInputTruth, semantic.OperatorInputAny,
	} {
		t.Run(string(input), func(t *testing.T) {
			for _, diagnostic := range Validate(oneRecordExampleOperator(input, semantic.RowCellNotFetched)) {
				if diagnostic.Code == "INVALID_SEMANTIC_OPERATOR_CASE" {
					t.Fatalf("the not-read word was refused for a %s input: %s", input, diagnostic.Message)
				}
			}
		})
	}
}

// The same cells in the multi-input form are read the same way: the change is
// about the spelling a cell is written in, not about how many inputs a rule has.
func TestAMultiInputExampleReadsEachCellsOwnType(t *testing.T) {
	for _, tc := range []struct {
		cell     string
		dateCell string
	}{
		{cell: `"A-100"`, dateCell: "2026-04-01"},
		{cell: `"100"`, dateCell: "2026-04-10"},
	} {
		world := ir.World{Semantics: []semantic.Namespace{{
			ID: "sales",
			Operators: []semantic.Operator{{
				ID: "sales.pair", Symbol: "pair",
				Input: semantic.OperatorInputText,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: semantic.OperatorInputText},
					{Name: "when", Type: semantic.OperatorInputDate},
				},
				Cases: []semantic.OperatorCase{{
					Inputs: map[string]string{"value": tc.cell, "when": tc.dateCell}, Satisfied: true,
				}},
			}},
		}}}
		diagnostics := Validate(world)
		for _, diagnostic := range diagnostics {
			if diagnostic.Code == "INVALID_SEMANTIC_OPERATOR_CASE" {
				t.Fatalf("the multi-input example %s / %s was refused: %s", tc.cell, tc.dateCell, diagnostic.Message)
			}
		}
	}
	// A multi-input example whose text cell is not quoted is refused, so the
	// reading above is not a blanket acceptance.
	bad := ir.World{Semantics: []semantic.Namespace{{
		ID: "sales",
		Operators: []semantic.Operator{{
			ID: "sales.pair", Symbol: "pair",
			Input: semantic.OperatorInputText,
			Inputs: []semantic.OperatorInputDeclaration{
				{Name: "value", Type: semantic.OperatorInputText},
				{Name: "when", Type: semantic.OperatorInputDate},
			},
			Cases: []semantic.OperatorCase{{
				Inputs: map[string]string{"value": "A-100", "when": "2026-04-01"}, Satisfied: true,
			}},
		}},
	}}}
	var found bool
	for _, diagnostic := range Validate(bad) {
		if diagnostic.Code == "INVALID_SEMANTIC_OPERATOR_CASE" {
			found = true
		}
	}
	if !found {
		t.Fatal("an unquoted text cell was accepted for a text input")
	}
}
