package decisiongen

// This file is emitted as support code next to the generated decision function.
// It is written by hand here because the decimal comparison is the same for
// every table: a comparison of two exact decimals, never a binary float.
//
// It is deliberately small. The generated branch reads as the table's cells do
// (>= lower, < upper); the arithmetic that decides what "0.5 < 1" means lives
// here, once.

import (
	"fmt"
	"math/big"
)

// parseDecisionDecimal reads a decimal spelling exactly. It accepts the
// spellings a table cell accepts: digits, an optional minus sign and an
// optional fraction, with no exponent, no grouping and no leading zero.
func parseDecisionDecimal(text string) (*big.Rat, error) {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, fmt.Errorf("%q is not a decimal", text)
	}
	return value, nil
}

// decisionNumberAtLeast reports whether the spelling is at least bound, or
// strictly greater when closed is false.
func decisionNumberAtLeast(spelling, bound string, closed bool) bool {
	value, err := parseDecisionDecimal(spelling)
	if err != nil {
		return false
	}
	limit, ok := new(big.Rat).SetString(bound)
	if !ok {
		return false
	}
	comparison := value.Cmp(limit)
	if closed {
		return comparison >= 0
	}
	return comparison > 0
}

// decisionNumberAtMost reports whether the spelling is at most bound, or
// strictly less when closed is false.
func decisionNumberAtMost(spelling, bound string, closed bool) bool {
	value, err := parseDecisionDecimal(spelling)
	if err != nil {
		return false
	}
	limit, ok := new(big.Rat).SetString(bound)
	if !ok {
		return false
	}
	comparison := value.Cmp(limit)
	if closed {
		return comparison <= 0
	}
	return comparison < 0
}
