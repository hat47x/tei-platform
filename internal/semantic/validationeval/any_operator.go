package validationeval

import (
	"fmt"

	"tei/internal/semantic"
)

// tei.any.same-as decides "the value holds exactly the other value", for inputs
// declared `any`. A value of an `any` input keeps the type it was read as
// (decision section 8.4), so this implementation compares the two values as the
// values they were read as: a number and a text that spell the same characters
// are different values and are never the same.
//
// The reader reports each value's type, so this implementation never chooses a
// type to compare in: it refuses a value that states no type, because answering
// from a value nobody read would answer a question about a different value.
func anySameAs(values map[string]semantic.OperatorValue) (bool, error) {
	value, ok := values["value"]
	if !ok {
		return false, fmt.Errorf("same-as reads an input named \"value\"; the rule supplied no value input")
	}
	other, ok := values["other"]
	if !ok {
		return false, fmt.Errorf("same-as reads an input named \"other\"; the rule supplied no other input")
	}
	// An `any` value carries the type it was read as beside the value, so the
	// comparison reads the kind from there rather than choosing one.
	if value.Any == nil || !value.Any.Valid() {
		return false, fmt.Errorf("same-as reads a value of any type; its input was not read as one")
	}
	if other.Any == nil || !other.Any.Valid() {
		return false, fmt.Errorf("same-as reads a value of any type; the other input was not read as one")
	}
	return sameAnyOperatorValue(value, other)
}

// everyAnyDifferent compares values paired by row, without treating an
// unknown comparison as either equality or inequality.
func everyAnyDifferent(rows map[string][]RowValueReading) (Tri, error) {
	values, hasValues := rows["value"]
	others, hasOthers := rows["other"]
	if !hasValues || !hasOthers || len(values) != len(others) {
		return TriMaybe, fmt.Errorf("every-different-from requires value and other columns of the same length")
	}
	answer := TriYes
	for i, value := range values {
		other := others[i]
		if (value.State == ValuePresent && value.Value.Kind() != semantic.OperatorInputAny) ||
			(other.State == ValuePresent && other.Value.Kind() != semantic.OperatorInputAny) {
			return TriMaybe, fmt.Errorf("every-different-from received an invalid value in row %d", i)
		}
		if value.State != ValuePresent || other.State != ValuePresent {
			if answer == TriYes {
				answer = TriMaybe
			}
			continue
		}
		same, err := sameAnyOperatorValue(value.Value, other.Value)
		if err != nil {
			return TriMaybe, err
		}
		if same {
			answer = TriNo
		}
	}
	return answer, nil
}

// someAnySame decides "some row's value is exactly the other value", the
// existential dual of every-different-from (decision section 18).
//
// every-different-from states ∀x. x != other, so its dual is
// ∃x. ¬(x != other), that is ∃x. x = other. It is NOT
// "some row's value differs" — that is someAnyDifferent, the dual of
// every-same-as, and the two answer different questions.
//
// A row whose two values are the same is the witness and answers TriYes; a
// row whose values differ is a counterexample and answers TriNo. A row whose
// values were not read answers TriMaybe, so the row's own reason is reported
// unless a witness was seen. The empty relation refutes "some row is the
// same".
func someAnySame(rows map[string][]RowValueReading) (Tri, error) {
	return someAnyComparison(rows, true)
}

// someAnyDifferent decides "some row's value differs from the other value",
// the existential dual of every-same-as.
//
// every-same-as states ∀x. x = other, so its dual is ∃x. ¬(x = other), that
// is ∃x. x != other.
//
// A row whose two values differ is the witness and answers TriYes; a row
// whose values are the same is a counterexample and answers TriNo. A row
// whose values were not read answers TriMaybe. The empty relation refutes
// "some row differs".
func someAnyDifferent(rows map[string][]RowValueReading) (Tri, error) {
	return someAnyComparison(rows, false)
}

// someAnyComparison is the shared fold of both existential duals. wantSame
// states which answer the witness is: the same value or a different one.
//
// The two duals must ask the question per row rather than across rows: a row's
// value is compared with that row's other value, exactly as the universal
// forms do, so a column whose rows were reordered cannot pair values that do
// not belong together.
func someAnyComparison(rows map[string][]RowValueReading, wantSame bool) (Tri, error) {
	values, hasValues := rows["value"]
	others, hasOthers := rows["other"]
	if !hasValues || !hasOthers || len(values) != len(others) {
		return TriMaybe, fmt.Errorf("some-same-as and some-different-from require value and other columns of the same length")
	}
	answers := make([]Tri, 0, len(values))
	for i, value := range values {
		other := others[i]
		if (value.State == ValuePresent && value.Value.Kind() != semantic.OperatorInputAny) ||
			(other.State == ValuePresent && other.Value.Kind() != semantic.OperatorInputAny) {
			return TriMaybe, fmt.Errorf("some-same-as and some-different-from received an invalid value in row %d", i)
		}
		if value.State != ValuePresent || other.State != ValuePresent {
			answers = append(answers, TriMaybe)
			continue
		}
		same, err := sameAnyOperatorValue(value.Value, other.Value)
		if err != nil {
			return TriMaybe, err
		}
		if same == wantSame {
			answers = append(answers, TriYes)
			continue
		}
		answers = append(answers, TriNo)
	}
	return TriFold(TriNo, TriOr, answers), nil
}

// sameAnyOperatorValue compares two values of an `any` input as the values they
// were read as, so a number and a text that spell the same characters are
// different values and are never the same. It is the comparison both the one
// record form (tei.any.same-as) and the row form (tei.any.every-same-as) use,
// so the two cannot come to disagree about what "the same value" means.
func sameAnyOperatorValue(value, other semantic.OperatorValue) (bool, error) {
	if value.Any == nil || !value.Any.Valid() {
		return false, fmt.Errorf("same-as reads a value of any type; its input was not read as one")
	}
	if other.Any == nil || !other.Any.Valid() {
		return false, fmt.Errorf("same-as reads a value of any type; the other input was not read as one")
	}
	if value.Any.Type != other.Any.Type {
		return false, nil
	}
	switch value.Any.Type {
	case semantic.OperatorInputNumber:
		return value.Any.Number.Cmp(other.Any.Number) == 0, nil
	case semantic.OperatorInputDate:
		return value.Any.Date.Compare(*other.Any.Date) == 0, nil
	case semantic.OperatorInputText:
		return *value.Any.Text == *other.Any.Text, nil
	case semantic.OperatorInputTruth:
		return *value.Any.Truth == *other.Any.Truth, nil
	default:
		return false, fmt.Errorf("same-as cannot compare a value read as %s", value.Any.Type)
	}
}
