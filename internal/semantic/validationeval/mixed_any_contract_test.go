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

// A non-number input requires ValueRows even when the example contains no
// present values. Check the signature, not the accidental contents of a row.
func TestANumberRowsImplementationIsRefusedForATypedRowSignature(t *testing.T) {
	for _, kind := range []semantic.OperatorInput{
		semantic.OperatorInputText, semantic.OperatorInputDate,
		semantic.OperatorInputTruth, semantic.OperatorInputAny,
	} {
		// Use a real literal of each declared type, not a decimal that would
		// accidentally conceal the incompatible row reader.
		present := map[semantic.OperatorInput]string{
			semantic.OperatorInputText:  `"A"`,
			semantic.OperatorInputDate:  "2026-04-01",
			semantic.OperatorInputTruth: "true",
			semantic.OperatorInputAny:   `"A"`,
		}[kind]
		for _, example := range []struct {
			name string
			rows []semantic.OperatorRowCase
		}{
			{"no-examples", nil},
			{"empty-collection", []semantic.OperatorRowCase{{Rows: []map[string]string{}, Answer: semantic.OperatorRowSatisfied}}},
			{"null", []semantic.OperatorRowCase{{Rows: []map[string]string{{"value": "5", "other": ""}}, Answer: semantic.OperatorRowSatisfied}}},
			{"unread", []semantic.OperatorRowCase{{Rows: []map[string]string{{"value": "5", "other": "not-fetched"}}, Answer: semantic.OperatorRowSatisfied}}},
			{"present", []semantic.OperatorRowCase{{Rows: []map[string]string{{"value": "5", "other": present}}, Answer: semantic.OperatorRowSatisfied}}},
		} {
			t.Run(string(kind)+"/"+example.name, func(t *testing.T) {
				contract := semantic.Operator{
					ID: "sales.typed_rows", Symbol: "typed_rows", Input: semantic.OperatorInputNumber,
					Inputs: []semantic.OperatorInputDeclaration{
						{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
						{Name: "other", Type: kind, OfEachRow: true},
					},
					RowCases: example.rows,
				}
				calls := 0
				implementation := validationeval.OperatorImplementation{
					Operator: contract.ID, Input: contract.Input,
					NumberRows: func(map[string][]validationeval.NumberReading) (validationeval.Tri, error) {
						calls++
						return validationeval.TriYes, nil
					},
				}
				err := validationeval.CheckImplementationMatchesContract(contract, implementation)
				if err == nil || !strings.Contains(err.Error(), "declares a non-number input") ||
					!strings.Contains(err.Error(), "decides rows as decimals") ||
					!strings.Contains(err.Error(), "other") || !strings.Contains(err.Error(), string(kind)) {
					t.Fatalf("expected refusal naming other/%s, got %v", kind, err)
				}
				if calls != 0 {
					t.Fatal("an implementation was asked about an incompatible signature")
				}
			})
		}
	}
}

// The shape check must preserve the existing three legitimate row paths.
// An explicitly empty collection is an example, not the absence of examples.
func TestCompatibleRowSignaturesStillCheckExamples(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input semantic.OperatorInput
	}{
		{"number", semantic.OperatorInputNumber},
		{"text", semantic.OperatorInputText},
		{"presence", semantic.OperatorInputPresence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract := semantic.Operator{
				ID: "sales.compatible_rows", Symbol: "compatible_rows", Input: tc.input,
				Inputs: []semantic.OperatorInputDeclaration{
					{Name: "value", Type: tc.input, OfEachRow: true},
				},
				RowCases: []semantic.OperatorRowCase{{Rows: []map[string]string{}, Answer: semantic.OperatorRowSatisfied}},
			}
			calls := 0
			implementation := validationeval.OperatorImplementation{Operator: contract.ID, Input: contract.Input}
			switch tc.input {
			case semantic.OperatorInputNumber:
				implementation.NumberRows = func(map[string][]validationeval.NumberReading) (validationeval.Tri, error) {
					calls++
					return validationeval.TriYes, nil
				}
			case semantic.OperatorInputText:
				implementation.ValueRows = func(map[string][]validationeval.RowValueReading) (validationeval.Tri, error) {
					calls++
					return validationeval.TriYes, nil
				}
			case semantic.OperatorInputPresence:
				implementation.PresenceRows = func(map[string][]validationeval.PresenceReading) (validationeval.Tri, error) {
					calls++
					return validationeval.TriYes, nil
				}
			}
			if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
				t.Fatalf("a compatible row signature was refused: %v", err)
			}
			if calls != 1 {
				t.Fatalf("expected exactly one example call, got %d", calls)
			}
		})
	}
}
