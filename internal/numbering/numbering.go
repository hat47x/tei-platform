// Package numbering issues sequence numbers under a declared contract. It is a
// reference implementation: the state is supplied by the caller, so the package
// does not read a database or a clock.
//
// A declared rule is issued with Contract.Issue: it takes the operation's one
// business date and a CounterStore whose commit unit matches the declared gaps.
// The business date is a calendar date held in UTC: the period key and the date
// part read its calendar fields, so a date in another Location is refused rather
// than read as another day. Concurrent issuers of a rule on a store that commits
// on its own re-read after a lost race (bounded), so they get distinct numbers.
//
// A reset restarts the counter, so the same number is issued again in the next
// period. With a date part that is a design error when the date part is coarser
// than the reset period (reset monthly with date part year). With no date part
// the repeat is the declared meaning of the reset (#5798: 2026-12-31 gives 6 and
// 2027-01-01 gives 1); uniqueness across periods is then the declaration's to
// keep, for example through a prefix or by reading the number together with its
// business date.
//
// X-TEA's Session.getNextNumber read a row, formatted the current value with a
// digit count and a prefix, optionally appended a modulus-10 check digit, then
// counted up and wrote the row back with an optimistic check on UPDCOUNTER whose
// result was never inspected (D:Session.java L1980–2009). An exception was
// swallowed and an empty string was returned (同 L2004–2007), so a failure
// looked like "no number" rather than a failure. On the digit limit the counter
// wrapped to 1 (countUpNumber, 同 L2061–2100), which reissues numbers that were
// already used. Here the contract names when the counter restarts and whether a
// number may go missing, and a full counter is a business refusal.
package numbering

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Overflow is the value a numbering-overflow column may carry. A counter never
// wraps: the only accepted values are empty and "stop".
type Overflow string

// OverflowStop refuses the issuance at the limit. It is the only behaviour; an
// empty value means the same.
const OverflowStop Overflow = "stop"

// CheckDigit names the check digit a number carries.
type CheckDigit string

const (
	// CheckDigitNone carries no check digit.
	CheckDigitNone CheckDigit = ""
	// CheckDigitModulus10Weighted adds one digit: each odd-positioned digit is
	// multiplied by three, the sum's remainder modulo ten is taken, and the
	// check digit is ten minus that remainder. X-TEA did exactly that
	// (D:Session.java L2044–2057).
	CheckDigitModulus10Weighted CheckDigit = "modulus10-weighted"
)

// ErrNumbering reports a configuration or state failure, not a business result.
// An exhausted counter is a business result and is reported as *Exhausted.
var ErrNumbering = errors.New("numbering cannot issue")

// Contract is the declared behaviour of one numbering rule.
type Contract struct {
	// Digits is the width of the numeric part, 1..9. X-TEA counted up with a
	// separate comparison per width (D:Session.java L2061–2100); the limit is
	// the same: ten to the power of the width.
	Digits int
	// Prefix is written before the number.
	Prefix string
	// CheckDigit names the check digit.
	CheckDigit CheckDigit
	// Overflow is empty or OverflowStop. It exists so that a declaration still
	// asking for a wrap is reported with how to migrate.
	Overflow Overflow
	// DatePart is the part of the business date the number carries, if any.
	DatePart DatePart
	// Reset and Gaps carry business meaning and have no default: Issue refuses
	// a contract that leaves either unstated.
	Reset Reset
	Gaps  Gaps
}

// State is the current counter a caller holds.
type State struct {
	// Current is the last issued value, or zero when nothing is issued.
	Current int
}

func (c Contract) validate() error {
	if c.Digits < 1 || c.Digits > 9 {
		return fmt.Errorf("%w: digit width %d is outside 1..9", ErrNumbering, c.Digits)
	}
	switch c.CheckDigit {
	case CheckDigitNone, CheckDigitModulus10Weighted:
	default:
		return fmt.Errorf("%w: unsupported check digit %q", ErrNumbering, c.CheckDigit)
	}
	if err := refuseWrap(c.Overflow); err != nil {
		return err
	}
	switch c.Overflow {
	case "", OverflowStop:
	default:
		return fmt.Errorf("%w: unsupported overflow behaviour %q", ErrNumbering, c.Overflow)
	}
	switch c.DatePart {
	case DatePartNone, DatePartYear, DatePartMonth, DatePartDay:
	default:
		return fmt.Errorf("%w: unsupported date part %q", ErrNumbering, c.DatePart)
	}
	switch c.Reset {
	case "", ResetNever, ResetYearly, ResetMonthly, ResetDaily:
	default:
		return fmt.Errorf("%w: unsupported reset %q", ErrNumbering, c.Reset)
	}
	// A date part longer-lived than the reset period repeats numbers: reset
	// monthly with date part year gives 2026001 in January and again in February.
	// With no date part the number repeats across periods too, and that is the
	// declared meaning of a reset (#5798: 2026-12-31 is 6, 2027-01-01 is 1); the
	// declaration owns uniqueness then, e.g. by also keying on the period.
	if c.DatePart != DatePartNone && c.Reset != "" && c.Reset != ResetNever && resetSpan[c.Reset] < datePartSpan[c.DatePart] {
		return fmt.Errorf("%w: reset %s restarts the counter inside one %s, so the number would repeat: declare a date part no coarser than the reset period (or reset never)", ErrNumbering, c.Reset, c.DatePart)
	}
	switch c.Gaps {
	case "", GapsAllowed, GapsNotAllowed:
	default:
		return fmt.Errorf("%w: unsupported gaps policy %q", ErrNumbering, c.Gaps)
	}
	return nil
}

// resetSpan and datePartSpan order the periods by length: day, month, year.
var (
	resetSpan    = map[Reset]int{ResetDaily: 1, ResetMonthly: 2, ResetYearly: 3}
	datePartSpan = map[DatePart]int{DatePartDay: 1, DatePartMonth: 2, DatePartYear: 3}
)

// refuseWrap reports a declaration that still asks for a wrap, however it is
// capitalised, with how to migrate.
func refuseWrap(overflow Overflow) error {
	if !strings.EqualFold(string(overflow), "wrap") {
		return nil
	}
	return fmt.Errorf(`%w: numbering-overflow "wrap" is no longer supported, because a wrapped counter reissues used numbers: remove the value (or write "stop"), so that a full counter is refused as sequence-exhausted; if the sequence must restart, declare numbering-reset (yearly, monthly, or daily) with numbering-date-part, otherwise widen numbering-digits`, ErrNumbering)
}

// Limit is the largest value the width holds.
func (c Contract) Limit() int {
	limit := 1
	for i := 0; i < c.Digits; i++ {
		limit *= 10
	}
	return limit - 1
}

// Next issues the next number from the state and returns the new state. It is
// the counter arithmetic alone: a contract with a date part is refused, because
// only Issue is given a business date.
//
// The returned value is the counter, and the formatted number is what a record
// stores. A caller that cannot commit the returned state must not use the
// formatted number: the issuance and the state change belong to the same unit of
// work, which X-TEA's read-and-update did not guarantee (同 L1995–2002).
func (c Contract) Next(state State) (string, State, error) {
	next, nextState, err := c.NextValue(state)
	if err != nil {
		return "", state, err
	}
	formatted, err := c.Format(next)
	if err != nil {
		return "", state, err
	}
	return formatted, nextState, nil
}

// Format renders a counter value without changing the counter.
func (c Contract) Format(value int) (string, error) {
	if c.DatePart != DatePartNone {
		return "", fmt.Errorf("%w: a number with a date part needs the business date; use Issue", ErrNumbering)
	}
	return c.format("", value)
}

func (c Contract) format(datePart string, value int) (string, error) {
	if err := c.validate(); err != nil {
		return "", err
	}
	if value < 0 || value > c.Limit() {
		return "", fmt.Errorf("%w: value %d does not fit %d digits", ErrNumbering, value, c.Digits)
	}
	digits := strconv.Itoa(value)
	for len(digits) < c.Digits {
		digits = "0" + digits
	}
	if c.CheckDigit == CheckDigitNone {
		return c.Prefix + datePart + digits, nil
	}
	check, err := modulus10Weighted(digits)
	if err != nil {
		return "", err
	}
	return c.Prefix + datePart + digits + strconv.Itoa(check), nil
}

// modulus10Weighted returns the check digit for the digits.
//
// X-TEA appended the raw difference "10 - sum mod 10" (D:Session.java L2053),
// so a remainder of zero produced the two-character string "10" and the number
// carried one more character than its width. This implementation takes the
// difference modulo ten, so the check digit is always one character. The
// difference is visible in a test rather than smoothed away silently.
func modulus10Weighted(digits string) (int, error) {
	sum := 0
	for index := 0; index < len(digits); index++ {
		value, err := strconv.Atoi(string(digits[index]))
		if err != nil {
			return 0, fmt.Errorf("%w: %q is not a digit", ErrNumbering, digits[index])
		}
		if value%2 == 1 {
			value *= 3
		}
		sum += value
	}
	return (10 - sum%10) % 10, nil
}

// NextValue reports the counter a state would move to, without formatting. It
// exists so a caller can reserve the value before it knows the prefix. A full
// counter is refused as *Exhausted and the state is returned unchanged.
func (c Contract) NextValue(state State) (int, State, error) {
	if err := c.validate(); err != nil {
		return 0, state, err
	}
	if state.Current < 0 {
		return 0, state, fmt.Errorf("%w: the counter is negative", ErrNumbering)
	}
	if state.Current >= c.Limit() {
		return 0, state, &Exhausted{Current: state.Current, Limit: c.Limit()}
	}
	next := state.Current + 1
	return next, State{Current: next}, nil
}
