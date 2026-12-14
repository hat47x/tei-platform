package stdpart

import (
	"fmt"
	"math/big"
)

// NumberReading is one row's value of one numeric input of a row-scoped
// operator. State is "present" when the row holds the value, "null" when the
// column was read and holds no value, and "not-fetched" when it was not read.
// Value is set only in the present state.
type NumberReading struct {
	State string
	Value *big.Rat
}

// CheckNumberReading refuses a reading that contradicts itself.
func CheckNumberReading(reading NumberReading) error {
	switch reading.State {
	case "present":
		if reading.Value == nil {
			return fmt.Errorf("row-scoped comparison received a present row without a value")
		}
	case "null", "not-fetched":
		if reading.Value != nil {
			return fmt.Errorf("row-scoped comparison received the %s state together with a value", reading.State)
		}
	default:
		return fmt.Errorf("row-scoped comparison received the unknown state %q", reading.State)
	}
	return nil
}
