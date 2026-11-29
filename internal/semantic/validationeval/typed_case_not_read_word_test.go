package validationeval_test

import (
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Section 8.3: the writing for "not read" does not depend on the input's type, so
// a cell that states the word says nobody read that input. An example that leaves
// an input unread cannot be checked against an implementation, so it is refused
// with that reason instead of being read as a value of the type.
//
// Before this, the typed values path asked the type's parser for a value, so the
// refusal said "not-fetched is not a text; write it with quotes" — a message
// about the wrong thing.
func TestATypedCaseWithTheNotReadWordSaysNobodyReadIt(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText},
		},
		Cases: []semantic.OperatorCase{{
			Inputs:    map[string]string{"value": semantic.RowCellNotFetched, "other": `"A-1"`},
			Satisfied: true,
		}},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.same_text",
		Input:    semantic.OperatorInputText,
		Values: func(map[string]semantic.OperatorValue) (bool, error) {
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
	if strings.Contains(err.Error(), "is not a text") {
		t.Fatalf("the refusal names the type's spelling instead of the unread input: %v", err)
	}
	// The refusal names the input, so the author finds the cell.
	if !strings.Contains(err.Error(), `"value"`) {
		t.Fatalf("the refusal does not name the input: %v", err)
	}
}

// The typed cells that do state values are still read and decided, so the fix
// did not turn every typed example into a refusal.
func TestATypedCaseWithoutTheNotReadWordIsStillDecided(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText},
			{Name: "other", Type: semantic.OperatorInputText},
		},
		Cases: []semantic.OperatorCase{{
			Inputs:    map[string]string{"value": `"A-1"`, "other": `"A-1"`},
			Satisfied: true,
		}},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.same_text",
		Input:    semantic.OperatorInputText,
		Values: func(values map[string]semantic.OperatorValue) (bool, error) {
			if values["value"].Text == nil || values["other"].Text == nil {
				t.Fatal("a typed cell was not read as a text")
			}
			return *values["value"].Text == *values["other"].Text, nil
		},
	}
	if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
		t.Fatalf("a typed example that states values was refused: %v", err)
	}
}
