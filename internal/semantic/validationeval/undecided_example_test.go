package validationeval_test

import (
	"math/big"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8 says an example may state that a rule holds, that it does not, or
// that it cannot be told. An example that states "undecided" is a statement
// about the example's inputs (nobody read one of them), not about an
// implementation's answer, so the implementation is not asked about it.
//
// Before this, the one-record form refused `undecided` at the table
// ("expect is written satisfied or not-satisfied"), so an author could not write
// the third answer the design gives.
func TestAnUndecidedExampleIsNotAskedOfTheImplementation(t *testing.T) {
	contract := semantic.Operator{
		ID: nonNegative, Symbol: "non_negative", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
		},
		Cases: []semantic.OperatorCase{
			// A value nobody read says the example is undecided; the
			// implementation is not asked.
			{Inputs: map[string]string{"value": semantic.RowCellNotFetched}, Expected: semantic.OperatorExpectUndecided},
			// Two examples that are values still check the implementation.
			{Value: "0", Satisfied: true},
			{Value: "-1", Satisfied: false},
		},
	}
	var asked []string
	implementation := validationeval.OperatorImplementation{
		Operator: contract.ID, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) {
			asked = append(asked, value.RatString())
			return value.Sign() >= 0, nil
		},
	}
	source := &operatorSource{value: big.NewRat(5, 1)}
	got, err := validationeval.EvaluateWithOperators(discountRule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil || got != validationeval.ResultSatisfied {
		t.Fatalf("result=%q err=%v", got, err)
	}
	// The undecided example is skipped; the two value examples are asked, then
	// the rule's own value.
	if want := "0,-1,5"; strings.Join(asked, ",") != want {
		t.Fatalf("implementation was asked %v, want %s (the undecided example must not be asked)", asked, want)
	}
}

// An implementation that agrees with every value example is still accepted when
// an undecided example is beside them: the undecided example neither replaces
// nor weakens the value checks.
func TestAnUndecidedExampleDoesNotWeakenTheOtherExamples(t *testing.T) {
	contract := semantic.Operator{
		ID: nonNegative, Symbol: "non_negative", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
		},
		Cases: []semantic.OperatorCase{
			{Value: "0", Satisfied: true},
			{Inputs: map[string]string{"value": semantic.RowCellNotFetched}, Expected: semantic.OperatorExpectUndecided},
		},
	}
	var asked []string
	positive := validationeval.OperatorImplementation{
		Operator: contract.ID, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) {
			asked = append(asked, value.RatString())
			return value.Sign() > 0, nil // agrees with 0? no: 0 is not > 0
		},
	}
	_, err := validationeval.EvaluateWithOperators(discountRule, &operatorSource{value: big.NewRat(5, 1)},
		validationeval.Operators{
			Declared:        []semantic.Operator{contract},
			Implementations: []validationeval.OperatorImplementation{positive},
		})
	if err == nil {
		t.Fatal("an implementation that answers the 0 example differently was accepted")
	}
	if strings.Contains(strings.Join(asked, ","), "not-fetched") {
		t.Fatalf("the undecided example was asked: %v", asked)
	}
}
