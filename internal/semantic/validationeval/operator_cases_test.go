package validationeval_test

import (
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The contract states three examples of "not negative". They were written
// from the meaning of the words, not taken from an implementation.
var nonNegativeWithCases = semantic.Operator{
	ID: nonNegative, Symbol: "non_negative", Input: semantic.OperatorInputNumber,
	Cases: []semantic.OperatorCase{
		{Value: "300", Satisfied: true},
		{Value: "0", Satisfied: true},
		{Value: "-0.01", Satisfied: false},
	},
}

func numberImplementation(decide func(*big.Rat) (bool, error)) (validationeval.OperatorImplementation, *[]string) {
	var asked []string
	return validationeval.OperatorImplementation{
		Operator: nonNegative, Input: semantic.OperatorInputNumber,
		Number: func(value *big.Rat) (bool, error) {
			asked = append(asked, value.RatString())
			return decide(value)
		},
	}, &asked
}

func TestImplementationAgreeingWithTheExamplesDecidesTheRule(t *testing.T) {
	implementation, asked := numberImplementation(func(value *big.Rat) (bool, error) { return value.Sign() >= 0, nil })
	source := &operatorSource{value: big.NewRat(5, 1)}
	got, err := validationeval.EvaluateWithOperators(discountRule, source, validationeval.Operators{
		Declared:        []semantic.Operator{nonNegativeWithCases},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil || got != validationeval.ResultSatisfied {
		t.Fatalf("result=%q err=%v", got, err)
	}
	// The examples are asked first, in the order written, then the real value.
	if want := "300,0,-1/100,5"; strings.Join(*asked, ",") != want {
		t.Fatalf("implementation was asked %v, want %s", *asked, want)
	}
	if strings.Join(source.calls, ",") != "Number(sales.order_line.discount)" {
		t.Fatalf("source calls=%v", source.calls)
	}
}

// The real value 5 is satisfied under "not negative", "not zero", and
// "positive" alike. Only the example for 0 tells them apart, so without the
// examples a wrong implementation would pass on this data.
func TestImplementationDisagreeingWithAnExampleIsNotUsed(t *testing.T) {
	wrong := map[string]func(*big.Rat) (bool, error){
		"not zero":     func(value *big.Rat) (bool, error) { return value.Sign() != 0, nil },
		"positive":     func(value *big.Rat) (bool, error) { return value.Sign() > 0, nil },
		"always true":  func(*big.Rat) (bool, error) { return true, nil },
		"always false": func(*big.Rat) (bool, error) { return false, nil },
		"negated":      func(value *big.Rat) (bool, error) { return value.Sign() < 0, nil },
	}
	for name, decide := range wrong {
		t.Run(name, func(t *testing.T) {
			implementation, _ := numberImplementation(decide)
			source := &operatorSource{value: big.NewRat(5, 1)}
			got, err := validationeval.EvaluateWithOperators(discountRule, source, validationeval.Operators{
				Declared:        []semantic.Operator{nonNegativeWithCases},
				Implementations: []validationeval.OperatorImplementation{implementation},
			})
			if err == nil || got != "" || !strings.Contains(err.Error(), "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
				t.Fatalf("a wrong implementation decided the rule: %q %v", got, err)
			}
			if len(source.calls) != 0 {
				t.Fatalf("real data was read for an implementation that failed the examples: %v", source.calls)
			}
		})
	}

	// The same wrong implementation is accepted when the contract states no
	// example. This is what the examples buy.
	implementation, _ := numberImplementation(wrong["not zero"])
	got, err := validationeval.EvaluateWithOperators(discountRule, &operatorSource{value: big.NewRat(5, 1)}, validationeval.Operators{
		Declared:        []semantic.Operator{nonNegativeContract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if err != nil || got != validationeval.ResultSatisfied {
		t.Fatalf("without examples: %q %v", got, err)
	}
}

func TestImplementationFailingOnAnExampleIsNotUsed(t *testing.T) {
	failed := errors.New("cannot decide")
	implementation, _ := numberImplementation(func(value *big.Rat) (bool, error) {
		if value.Sign() == 0 {
			return false, failed
		}
		return true, nil
	})
	source := &operatorSource{value: big.NewRat(5, 1)}
	got, err := validationeval.EvaluateWithOperators(discountRule, source, validationeval.Operators{
		Declared:        []semantic.Operator{nonNegativeWithCases},
		Implementations: []validationeval.OperatorImplementation{implementation},
	})
	if !errors.Is(err, failed) || got != "" || len(source.calls) != 0 {
		t.Fatalf("result=%q err=%v source calls=%v", got, err, source.calls)
	}
}

func TestOperatorCaseValuesAreReadExactly(t *testing.T) {
	// Expected fractions are written by hand.
	for text, want := range map[string]*big.Rat{
		"0": new(big.Rat), "300": big.NewRat(300, 1), "-0.01": big.NewRat(-1, 100),
		"0.10": big.NewRat(1, 10), "12345678901234567890.5": func() *big.Rat { r, _ := new(big.Rat).SetString("24691357802469135781/2"); return r }(),
	} {
		got, err := semantic.ParseOperatorCaseValue(text)
		if err != nil || got.Cmp(want) != 0 {
			t.Fatalf("%q read as %v (%v), want %s", text, got, err, want.RatString())
		}
	}
	for _, text := range []string{"", "-", ".", "1e5", "1,000", "+1", "007", ".5", "5.", " 1", "1 ", "0x10", "1.2.3", "--1", "１"} {
		if got, err := semantic.ParseOperatorCaseValue(text); err == nil {
			t.Fatalf("%q was read as %s", text, got.RatString())
		}
	}
}

// RI-03: the declared direct read projection is not a fingerprint of the
// contract's examples or the selected implementation. Exercise the same
// evaluator and implementation selection, with independent expectations.
func TestEqualDirectReadsDoNotQualifyChangedOperatorExamplesOrSelection(t *testing.T) {
	before := nonNegativeContract
	after := before
	after.Cases = []semantic.OperatorCase{{Value: "0", Satisfied: true}}

	first, err := semantic.ProjectRuleDirectReads(discountRule, []semantic.Operator{before})
	if err != nil {
		t.Fatal(err)
	}
	second, err := semantic.ProjectRuleDirectReads(discountRule, []semantic.Operator{after})
	if err != nil {
		t.Fatal(err)
	}
	want := semantic.RuleDirectReads{
		Rule: discountRule.ID, Kind: semantic.ValidationOperator,
		Attribute: discountRule.Attribute, Operator: nonNegative,
		Inputs: []semantic.RuleInputRead{
			{Name: "value", Type: semantic.OperatorInputNumber, Attribute: discountRule.Attribute},
		},
	}
	if !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Fatalf("examples must not be confused with declared reads: before=%+v after=%+v want=%+v", first, second, want)
	}
	cases := []struct {
		name           string
		contract       semantic.Operator
		implementation string
		want           validationeval.Result
		wantError      string
		wantReads      []string
		wantCalls      int
	}{
		{"before example", before, "tei.number.non-zero", validationeval.ResultSatisfied, "", []string{"Number(sales.order_line.discount)"}, 1},
		{"after example", after, "tei.number.non-zero", "", "TEI_OPERATOR_IMPLEMENTATION_MISMATCH", nil, 1},
		{"new selection", after, "tei.number.non-negative", validationeval.ResultSatisfied, "", []string{"Number(sales.order_line.discount)"}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var called []validationeval.ImplementationCall
			impl, err := validationeval.ResolveImplementations(
				[]validationeval.ImplementationSelection{{Operator: nonNegative, Implementation: tc.implementation}},
				validationeval.BuiltinImplementations(),
				func(call validationeval.ImplementationCall) { called = append(called, call) },
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(called) != 0 {
				t.Fatalf("selection was confused with invocation: %+v", called)
			}
			source := &operatorSource{value: big.NewRat(5, 1)}
			got, err := validationeval.EvaluateWithOperators(discountRule, source, validationeval.Operators{
				Declared:        []semantic.Operator{tc.contract},
				Implementations: impl,
			})
			if got != tc.want || (tc.wantError == "" && err != nil) ||
				(tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError))) {
				t.Fatalf("result=%q err=%v, want %q error %q", got, err, tc.want, tc.wantError)
			}
			if !reflect.DeepEqual(source.calls, tc.wantReads) || len(called) != tc.wantCalls {
				t.Fatalf("source calls=%v implementation calls=%+v", source.calls, called)
			}
			for _, call := range called {
				if call.Operator != nonNegative || call.Implementation != tc.implementation {
					t.Fatalf("call was attributed to a different selection: %+v", call)
				}
			}
		})
	}
}
