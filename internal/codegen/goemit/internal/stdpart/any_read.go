// Code generated part of the Go target standard library.
package stdpart

import "fmt"

// AnyReading is one value of an `any` input as a reader saw it. State is
// "present", "null" or "not-fetched". Kind is the type the value was read as
// (number, date, text or truth), and Canonical is that value written one way,
// so two values are the same exactly when their kinds and canonical forms are.
type AnyReading struct {
	State     string
	Kind      string
	Canonical string
}

// CheckAnyReading reports a reading that contradicts itself or names a state the
// any comparisons do not know.
func CheckAnyReading(reading AnyReading) error {
	switch reading.State {
	case "present":
		if reading.Kind == "" {
			return fmt.Errorf("any comparison received a present value without a kind")
		}
		return nil
	case "null", "not-fetched":
		if reading.Kind != "" || reading.Canonical != "" {
			return fmt.Errorf("any comparison received the %s state together with a value", reading.State)
		}
		return nil
	default:
		return fmt.Errorf("any comparison received the unknown state %q", reading.State)
	}
}

// SameAny reports whether two present readings are the same value. Two values
// read as different kinds are never the same, even when they spell the same
// characters.
func SameAny(value, other AnyReading) bool {
	return value.Kind == other.Kind && value.Canonical == other.Canonical
}
