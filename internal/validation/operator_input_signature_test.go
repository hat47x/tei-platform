package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
)

// The compatibility type and first explicit type describe the same input.
// A malformed declaration is diagnosed once, with the operator as subject,
// rather than used to decide whether each referring attribute is compatible.
func TestOperatorInputSignatureTypesAgree(t *testing.T) {
	const number = semantic.OperatorInputNumber
	const text = semantic.OperatorInputText
	const date = semantic.OperatorInputDate
	const anyValue = semantic.OperatorInputAny
	const invalid = "INVALID_SEMANTIC_OPERATOR_INPUT"
	const needsNumber = "SEMANTIC_VALIDATION_OPERATOR_REQUIRES_NUMERIC_ATTRIBUTE"

	for _, tc := range []struct {
		name                  string
		mirror, first, second semantic.OperatorInput
		legacy                bool
		attributeType         core.CanonicalID
		code, detail          string
	}{
		{name: "legacy number", mirror: number, legacy: true, attributeType: "std.money"},
		{name: "legacy cannot read code", mirror: number, legacy: true, attributeType: "std.code", code: needsNumber, detail: "std.code"},
		{name: "explicit number", mirror: number, first: number, attributeType: "std.money"},
		{name: "explicit number cannot read code", mirror: number, first: number, attributeType: "std.code", code: needsNumber, detail: "std.code"},
		{name: "explicit text", mirror: text, first: text, attributeType: "std.code"},
		{name: "explicit non-primary type can differ", mirror: number, first: number, second: text, attributeType: "std.money"},
		{name: "stale text mirror hides numeric requirement", mirror: text, first: number, attributeType: "std.code", code: invalid, detail: "its compatibility input says"},
		{name: "stale any mirror hides numeric requirement", mirror: anyValue, first: number, attributeType: "std.code", code: invalid, detail: "its compatibility input says"},
		{name: "stale number mirror on text signature", mirror: number, first: text, attributeType: "std.money", code: invalid, detail: "its compatibility input says"},
		{name: "stale date mirror", mirror: date, first: number, attributeType: "std.money", code: invalid, detail: "its compatibility input says"},
		{name: "unknown first kind", mirror: number, first: "bogus", attributeType: "std.money", code: invalid, detail: `unknown type "bogus"`},
		{name: "blank explicit first kind", mirror: number, attributeType: "std.money", code: invalid, detail: `unknown type ""`},
		{name: "unknown second kind", mirror: number, first: number, second: "bogus", attributeType: "std.money", code: invalid, detail: `unknown type "bogus"`},
		{name: "missing legacy mirror with explicit signature", first: number, attributeType: "std.money", code: invalid, detail: `invalid input ""`},
		{name: "missing legacy mirror alone", legacy: true, attributeType: "std.money", code: invalid, detail: `invalid input ""`},
	} {
		for _, name := range []string{"value", "amount"} {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				world := validateInputTypeWorld(map[core.CanonicalID]core.CanonicalID{
					"sales.order_line.probe": tc.attributeType,
				}, tc.mirror)
				operator := &world.Semantics[0].Operators[0]
				operator.InputName = name
				if !tc.legacy {
					operator.Inputs = []semantic.OperatorInputDeclaration{{Name: name, Type: tc.first}}
					if tc.second != "" {
						operator.Inputs = append(operator.Inputs, semantic.OperatorInputDeclaration{Name: "limit", Type: tc.second})
						world.Semantics[0].Validations[0].Inputs = []semantic.ValidationInputAssignment{{Name: "limit", Value: `"X"`}}
					}
				}

				got := validateSemanticBusinessValidations(world)
				if tc.code == "" {
					if len(got) != 0 {
						t.Fatalf("valid contract refused: %+v", got)
					}
					return
				}
				wantID := string(world.Semantics[0].Validations[0].ID)
				if tc.code == invalid {
					wantID = string(operator.ID)
				}
				if len(got) != 1 || got[0].Code != tc.code || got[0].Subject == nil ||
					got[0].Subject.ID != wantID || !strings.Contains(got[0].Message, tc.detail) {
					t.Fatalf("diagnostics = %+v, want %s on %s mentioning %q", got, tc.code, wantID, tc.detail)
				}
			})
		}
	}
}
