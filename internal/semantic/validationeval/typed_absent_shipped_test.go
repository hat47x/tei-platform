package validationeval_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The shipped implementation's typed absence reader is what makes a declared
// `absent as` mapping reach an implementation (decision section 8.7). These
// tests ask the shipped reader through ResolveImplementations, so a name that
// the binary does not read stays refused even when the declaration is accepted.
func TestTheShippedDateImplementationReadsTheOpenName(t *testing.T) {
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.not_before", Implementation: "tei.day.not-before"}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("the shipped day implementation did not resolve: %v", err)
	}
	if len(resolved) != 1 || resolved[0].AbsentValue == nil {
		t.Fatalf("the shipped day implementation states no typed absence reader: %+v", resolved)
	}
	value, ok := resolved[0].AbsentValue("open")
	if !ok || value == nil || value.Date == nil {
		t.Fatalf("open did not read as a calendar day: %+v ok=%v", value, ok)
	}
	if want := day(1, 1, 1); value.Date.Compare(want) != 0 {
		t.Fatalf("open read as %v, want the earliest day, which no deadline constrains", value.Date)
	}
	if _, ok := resolved[0].AbsentValue("zero"); ok {
		t.Fatal("the day implementation read a number's mapping name; a day is not a number")
	}
}

// A text that holds no value reads as the empty text under `empty`, and the
// shipped text implementation states that name.
func TestTheShippedTextImplementationReadsTheEmptyName(t *testing.T) {
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.same", Implementation: "tei.text.same-as"}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("the shipped text implementation did not resolve: %v", err)
	}
	value, ok := resolved[0].AbsentValue("empty")
	if !ok || value == nil || value.Text == nil || *value.Text != "" {
		t.Fatalf("empty did not read as the empty text: %+v ok=%v", value, ok)
	}
}

// A truth that holds no value reads as false under `false`, and the shipped
// truth implementation states that name.
func TestTheShippedTruthImplementationReadsTheFalseName(t *testing.T) {
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.settled", Implementation: "tei.truth.is-true"}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("the shipped truth implementation did not resolve: %v", err)
	}
	value, ok := resolved[0].AbsentValue("false")
	if !ok || value == nil || value.Truth == nil || *value.Truth {
		t.Fatalf("false did not read as the truth false: %+v ok=%v", value, ok)
	}
}

// The implementation that decides a day never hands the mapped value to the
// numerical field: the typed absence is a semantic.OperatorValue (section 8.7),
// so a date cannot be read as a number even when a mapping is declared.
func TestATypedAbsentReaderCannotAnswerWithANumberForADayInput(t *testing.T) {
	resolved, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.not_before", Implementation: "tei.day.not-before"}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	value, _ := resolved[0].AbsentValue("zero")
	if value != nil && value.Date == nil {
		t.Fatalf("a number was accepted as a day's mapped value: %+v", value)
	}
	_ = semantic.OperatorInputDate
}
