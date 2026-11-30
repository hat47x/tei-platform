package validationeval_test

import (
	"errors"
	"math/big"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8.3 reads a blank cell as "the input holds no value", and section 5
// says an implementation is asked only about the values it is given. So an
// example that states satisfied or not-satisfied for a blank input cannot be
// checked against an implementation: the answer of an absent value depends on
// the reader's rule (a declared reading, or "undecided"), which the
// implementation never sees. The refusal names that reason, and the
// implementation is not asked at all.
func TestAnExampleWithABlankInputIsRefusedBeforeTheImplementationIsAsked(t *testing.T) {
	var asked []string
	implementation := validationeval.OperatorImplementation{
		Operator: nonNegative, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) {
			asked = append(asked, value.RatString())
			return value.Sign() >= 0, nil
		},
	}
	for _, tc := range []struct {
		name    string
		example semantic.OperatorCase
	}{
		{
			name:    "single-value form, blank cell",
			example: semantic.OperatorCase{ValueHoldsNoValue: true, Satisfied: true},
		},
		{
			name:    "multi-input form, blank input named",
			example: semantic.OperatorCase{Inputs: map[string]string{"value": semantic.RowCellNoValue}, Satisfied: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asked = nil
			contract := semantic.Operator{
				ID: nonNegative, Symbol: "non_negative", Input: semantic.OperatorInputNumber,
				Cases: []semantic.OperatorCase{tc.example},
				// The contract declares one input, so the example's shape is
				// the single-value form either way.
			}
			err := validationeval.CheckImplementationMatchesContract(contract, implementation)
			if err == nil {
				t.Fatal("an example that states an answer for an absent value was accepted")
			}
			if !errors.Is(err, validationeval.ErrOperatorExampleHoldsNoValue) {
				t.Fatalf("the refusal does not name the reason: %v", err)
			}
			if !strings.Contains(err.Error(), "holds no value") {
				t.Fatalf("the refusal does not say the input holds no value: %v", err)
			}
			if len(asked) != 0 {
				t.Fatalf("the implementation was asked about an absent value: %v", asked)
			}
		})
	}
}

// The check uses the answer the example states. An undecided example is not
// asked about at all (section 8), so a blank input with undecided is accepted
// rather than refused as uncheckable.
func TestABlankInputWithAnUndecidedAnswerIsNotRefused(t *testing.T) {
	asked := 0
	implementation := validationeval.OperatorImplementation{
		Operator: nonNegative, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) {
			asked++
			return value.Sign() >= 0, nil
		},
	}
	contract := semantic.Operator{
		ID: nonNegative, Symbol: "non_negative", Input: semantic.OperatorInputNumber,
		Cases: []semantic.OperatorCase{{ValueHoldsNoValue: true, Expected: semantic.OperatorExpectUndecided}},
	}
	if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
		t.Fatalf("an undecided example with a blank input was refused: %v", err)
	}
	if asked != 0 {
		t.Fatalf("the implementation was asked about an undecided example: %d", asked)
	}
}
