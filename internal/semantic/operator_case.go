package semantic

import (
	"fmt"
	"math/big"
)

// OperatorCase is one example of an operator contract: for this value the
// operator answers satisfied, not satisfied, or that it cannot tell.
// Examples are stated by the author of the contract. They are not produced by
// an implementation, so an implementation can be checked against them.
type OperatorCase struct {
	// Value is a decimal number exactly as written, such as "300", "0", or
	// "-0.01". It is kept as text so no precision is lost or invented.
	//
	// It states the example of a SINGLE-input operator. A declaration that
	// lists more than one input states its example as one value per input name
	// in Inputs instead, because one value cannot say what the other inputs
	// held.
	Value string `json:"value"`
	// Satisfied is the answer of a two-value example. It is read only when
	// Expected is empty; an example that states undecided has no
	// satisfied/not-satisfied answer, so the field keeps the zero value false
	// and is never read as not-satisfied (section 8).
	Satisfied bool `json:"satisfied"`
	// Expected is the answer an example states when it may be undecided
	// (section 8: "期待には、成立、不成立、判定できないを書ける"). It is empty
	// for the two-value JSON form, whose answer is Satisfied, so that JSON is
	// unchanged.
	Expected OperatorExpect `json:"expected,omitempty"`
	// Inputs holds one decimal text per declared input name, in the spelling
	// the declaration gave. It is set only for a multi-input example; a
	// single-input example leaves it empty and uses Value, so its JSON is
	// unchanged.
	Inputs map[string]string `json:"inputs,omitempty"`
	// ValueNoValue states that the single-value form's cell was written and
	// holds no value (section 8.3: the empty cell is a record that holds no
	// value, which is not the same as a cell nobody wrote). It is not the same
	// as Value being empty: an empty Value is the zero value, which says no
	// cell was stated at all. A text input keeps the two apart, because an
	// empty cell is no value and `""` is a text of length zero.
	ValueNoValue bool `json:"valueNoValue,omitempty"`
	// NoValueInputs names the inputs whose cell in a multi-input example was
	// written and holds no value (section 8.3). The empty cell states "the
	// record holds no value" for every type, and the row-set form already reads
	// it that way (RowCellNoValue); this carries the same state for the
	// one-record form's per-input columns. It is a set rather than an empty
	// text in Inputs, because an empty text is a value some other input might
	// legitimately state and because a text input keeps the empty cell apart
	// from `""`.
	NoValueInputs map[string]bool `json:"noValueInputs,omitempty"`
}

// OperatorExpect is the answer an example states. Section 8 lets an example
// state that a rule holds, that it does not, or that the example's inputs leave
// it undecided.
//
// A field of its own is used rather than a bool: "states not satisfied" and "states
// undecided" are different answers, and one bool cannot tell them apart. Reading
// an undecided example as not-satisfied would demand an answer the example did
// not state.
type OperatorExpect string

const (
	OperatorExpectSatisfied    OperatorExpect = "satisfied"
	OperatorExpectNotSatisfied OperatorExpect = "not-satisfied"
	// OperatorExpectUndecided is the answer of an example whose inputs leave
	// the rule undecided (an input nobody read, for instance). The
	// implementation is not asked about it.
	OperatorExpectUndecided OperatorExpect = "undecided"
)

// Valid reports whether this is an answer an example may state.
func (e OperatorExpect) Valid() bool {
	switch e {
	case OperatorExpectSatisfied, OperatorExpectNotSatisfied, OperatorExpectUndecided:
		return true
	}
	return false
}

// Answer returns the answer this example states, reading the two-value JSON
// form (Satisfied, no Expected) as satisfied or not satisfied.
func (c OperatorCase) Answer() OperatorExpect {
	if c.Expected != "" {
		return c.Expected
	}
	if c.Satisfied {
		return OperatorExpectSatisfied
	}
	return OperatorExpectNotSatisfied
}

// SameOperatorCaseStates reports whether two examples state the same values,
// however they are written, so a table cannot list one example twice. A
// single-input example compares its one value; a multi-input example compares
// every input it states and requires the same input names.
func SameOperatorCaseStates(left, right OperatorCase) bool {
	if left.ValueNoValue != right.ValueNoValue {
		return false
	}
	if len(left.NoValueInputs) != len(right.NoValueInputs) {
		return false
	}
	for name := range left.NoValueInputs {
		if !right.NoValueInputs[name] {
			return false
		}
	}
	if len(left.Inputs) != len(right.Inputs) {
		return false
	}
	if len(left.Inputs) == 0 {
		if left.ValueNoValue {
			return true
		}
		return SameOperatorCaseValue(left.Value, right.Value)
	}
	for name, value := range left.Inputs {
		other, present := right.Inputs[name]
		if !present {
			return false
		}
		// A presence input's cell states one of two words, and a cell nobody
		// read states the word for that, and neither is a decimal. Two such
		// cells state the same example when they are the same word. A decimal
		// keeps the number comparison, which reads "5" and "5.0" as one number
		// and never reads a word as one.
		if IsOperatorCasePresenceWord(value) || IsOperatorCaseNotFetchedWord(value) {
			if value != other {
				return false
			}
			continue
		}
		if !SameOperatorCaseValue(value, other) {
			return false
		}
	}
	return true
}

// OperatorCasePresencePresent and OperatorCasePresenceAbsent are the two words
// a presence input's example cell states. A presence input reads whether the
// attribute holds a value, not the value itself, so its example states one of
// these two words rather than a decimal.
const (
	OperatorCasePresencePresent = "present"
	OperatorCasePresenceAbsent  = "absent"
)

// IsOperatorCasePresenceWord reports whether the text is one of the two words a
// presence input's example cell may state.
//
// It lives here, beside the decimal reader, because the example table's reader
// reads every cell before the signature is known: a word this function accepts
// is carried as the cell's text and checked against the input's type at the
// Workspace, where the declaration is in hand.
func IsOperatorCasePresenceWord(text string) bool {
	switch text {
	case OperatorCasePresencePresent, OperatorCasePresenceAbsent:
		return true
	}
	return false
}

// IsOperatorCaseNotFetchedWord reports whether the text is the word a cell
// writes when its value was not read.
//
// It is the same word the row-set example's reader carries
// (`RowCellNotFetched`), and section 8.3 says the writing for "not read" does
// not depend on the input's type, so a one-record example's cell may write it
// too. It is not a decimal, so the one-record reader keeps it as written and
// the Workspace reads it against the input's type.
func IsOperatorCaseNotFetchedWord(text string) bool {
	return text == RowCellNotFetched
}

// ParseOperatorCaseValue reads the decimal text of an example. It accepts an
// optional minus sign, digits, and an optional fraction, and nothing else: no
// exponent, no digit grouping, no leading plus, no surrounding space. A text
// that might be read as another number is refused instead of approximated.
func ParseOperatorCaseValue(text string) (*big.Rat, error) {
	digits := text
	if len(digits) > 0 && digits[0] == '-' {
		digits = digits[1:]
	}
	seenDigit, seenPoint, fractionDigits := false, false, 0
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		switch {
		case c >= '0' && c <= '9':
			seenDigit = true
			if seenPoint {
				fractionDigits++
			}
		case c == '.' && !seenPoint && seenDigit:
			seenPoint = true
		default:
			return nil, fmt.Errorf("%q is not a decimal number; write digits with an optional minus sign and fraction, for example -0.01", text)
		}
	}
	// "007" might be meant as 7, as an octal number, or as a code. Refuse it.
	leadingZero := len(digits) > 1 && digits[0] == '0' && digits[1] != '.'
	if !seenDigit || seenPoint && fractionDigits == 0 || leadingZero {
		return nil, fmt.Errorf("%q is not a decimal number; write digits with an optional minus sign and fraction, for example -0.01", text)
	}
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, fmt.Errorf("%q is not a decimal number", text)
	}
	return value, nil
}

// SameOperatorCaseValue reports whether two example cells state the same
// value, however they are written.
//
// Two decimals are the same number ("0" and "0.0"). A cell of another type has
// one writing per type (section 8.3: a date is YYYY-MM-DD, a text is in
// double quotes, a truth is the word true or false), so it is the same value
// only when the two cells are written the same. A decimal and a cell of
// another type are never the same value: `100` and `"100"` state a number and a
// text, which section 8.4 keeps apart, and a date is not the decimal its digits
// happen to spell.
func SameOperatorCaseValue(left, right string) bool {
	a, errA := ParseOperatorCaseValue(left)
	b, errB := ParseOperatorCaseValue(right)
	if errA == nil && errB == nil {
		return a.Cmp(b) == 0
	}
	// Neither is a decimal (or only one is): the writing decides. Two cells of
	// the same non-decimal value are written identically, so equal text is the
	// same value and different text is a different value.
	return left == right
}
