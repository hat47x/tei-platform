package validationeval_test

import (
	"strings"
	"testing"

	"math/big"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8.3: the writing for "not read" does not depend on the input's type, so
// a cell that states the word says nobody read that input. An example that leaves
// an input unread cannot be checked against an implementation (section 5), so it
// is refused with that reason instead of being read as a decimal the author never
// wrote.
//
// The typed values path was fixed first and its refusal said "not-fetched is not
// a text"; the numeric path kept saying "not-fetched is not a decimal number".
// This pins the numeric path's reason.
func TestANumericCaseWithTheNotReadWordSaysNobodyReadIt(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.within", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
		Cases: []semantic.OperatorCase{{
			Inputs:    map[string]string{"value": "5", "low": semantic.RowCellNotFetched, "high": "10"},
			Satisfied: true,
		}},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.within",
		Input:    semantic.OperatorInputNumber,
		Numbers: func(map[string]*big.Rat) (bool, error) {
			t.Fatal("an implementation was asked about an example whose input nobody read")
			return false, nil
		},
	}
	err := validationeval.CheckImplementationMatchesContract(contract, implementation)
	if err == nil {
		t.Fatal("an example that leaves an input unread was checked against the implementation")
	}
	if !strings.Contains(err.Error(), "not read") {
		t.Fatalf("the refusal does not state that the input was not read: %v", err)
	}
	if strings.Contains(err.Error(), "is not a decimal number") {
		t.Fatalf("the refusal names the decimal spelling instead of the unread input: %v", err)
	}
	if !strings.Contains(err.Error(), `"low"`) {
		t.Fatalf("the refusal does not name the input: %v", err)
	}
}

// The single-value form writes the same word, so it states the same thing rather
// than a decimal nobody wrote.
func TestASingleValueCaseWithTheNotReadWordSaysNobodyReadIt(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.non_negative", Input: semantic.OperatorInputNumber,
		Cases: []semantic.OperatorCase{{
			Value:     semantic.RowCellNotFetched,
			Satisfied: true,
		}},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.non_negative",
		Input:    semantic.OperatorInputNumber,
		Number: func(*big.Rat) (bool, error) {
			t.Fatal("an implementation was asked about an example whose value nobody read")
			return false, nil
		},
	}
	err := validationeval.CheckImplementationMatchesContract(contract, implementation)
	if err == nil {
		t.Fatal("an example whose value nobody read was checked against the implementation")
	}
	if !strings.Contains(err.Error(), "not read") {
		t.Fatalf("the refusal does not state that the value was not read: %v", err)
	}
}

// A numeric example that states values is still decided, so the fix did not turn
// every numeric example into a refusal.
func TestANumericCaseWithoutTheNotReadWordIsStillDecided(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.non_negative", Input: semantic.OperatorInputNumber,
		Cases: []semantic.OperatorCase{{
			Value:     "5",
			Satisfied: true,
		}},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.non_negative",
		Input:    semantic.OperatorInputNumber,
		Number:   func(value *big.Rat) (bool, error) { return value.Sign() >= 0, nil },
	}
	if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
		t.Fatalf("a numeric example that states a value was refused: %v", err)
	}
}
