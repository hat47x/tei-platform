package validationeval_test

import (
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The first input's type does not stand for the rest of an operator's
// signature. A contract that declares an input of a type other than `number`
// needs the implementation that receives the type-tagged value (section 8.4),
// whatever the first input's type is.
//
// Measured before this: an operator declaring `value: number`, `low: any`,
// `high: number` selected `tei.number.within` and the shape check accepted it,
// because the first input is a number and a multiple-input numeric implementation
// exists. The example's `any` cell was then read through the decimal reader, so
// the contract never asked the question its declaration names.
func TestANumberImplementationIsRefusedForAContractWithATypedInput(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.within_any", Symbol: "within_any", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputAny},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
	}
	// The numeric implementation is taken through the same resolver the product
	// uses, so the test does not hand-write the field it is checking.
	var available []validationeval.NamedImplementation
	for _, named := range validationeval.BuiltinImplementations() {
		if named.ID == "tei.number.within" {
			available = append(available, named)
		}
	}
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.within_any", Implementation: "tei.number.within"}},
		available, nil)
	if err != nil {
		t.Fatalf("the shipped implementation did not resolve: %v", err)
	}
	err = validationeval.CheckImplementationMatchesContract(contract, resolved[0])
	if err == nil {
		t.Fatal("a numeric implementation was accepted for a contract that declares an `any` input")
	}
	if !strings.Contains(err.Error(), "low") || !strings.Contains(err.Error(), string(semantic.OperatorInputAny)) {
		t.Fatalf("the refusal does not name the typed input: %v", err)
	}
}

// A numeric contract keeps the numeric implementation: this refuses the
// signature it cannot answer, not every numeric operator.
func TestANumberImplementationIsAcceptedForANumericContract(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.within", Symbol: "within", Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber},
			{Name: "low", Type: semantic.OperatorInputNumber},
			{Name: "high", Type: semantic.OperatorInputNumber},
		},
	}
	var available []validationeval.NamedImplementation
	for _, named := range validationeval.BuiltinImplementations() {
		if named.ID == "tei.number.within" {
			available = append(available, named)
		}
	}
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.within", Implementation: "tei.number.within"}},
		available, nil)
	if err != nil {
		t.Fatalf("the shipped implementation did not resolve: %v", err)
	}
	if err := validationeval.CheckImplementationMatchesContract(contract, resolved[0]); err != nil {
		t.Fatalf("a numeric contract was refused: %v", err)
	}
}

// A typed implementation keeps answering a contract that declares a day beside
// a number: the typed field reads each input in its declared type (section
// 8.4), so the first input's type does not decide the others.
func TestATypedImplementationIsAcceptedForAMixedContract(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.day_at_least", Symbol: "day_at_least", Input: semantic.OperatorInputDate,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputDate},
			{Name: "low", Type: semantic.OperatorInputDate},
		},
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.day_at_least",
		Input:    semantic.OperatorInputDate,
		Values:   func(map[string]semantic.OperatorValue) (bool, error) { return true, nil },
	}
	if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
		t.Fatalf("a typed implementation was refused for a day contract: %v", err)
	}
}
