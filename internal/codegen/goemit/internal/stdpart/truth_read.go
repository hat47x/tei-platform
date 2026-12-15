// Code generated part of the Go target standard library.
package stdpart

import "fmt"

// TruthReading is one truth of a relation as a reader saw it. State is
// "present" when a truth was read, "null" when the column was read and holds no
// value, and "not-fetched" when it was not read at all. Truth holds the truth
// only in the present state.
type TruthReading struct {
	State string
	Truth bool
}

// CheckTruthReading reports a state the truth comparisons do not know.
func CheckTruthReading(reading TruthReading) error {
	switch reading.State {
	case "present", "null", "not-fetched":
		return nil
	default:
		return fmt.Errorf("truth comparison received the unknown state %q", reading.State)
	}
}
