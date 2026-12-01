package stdpart

import (
	"fmt"
	"math/big"
)

// WithinReading carries the value, its acquisition state and its Read Attempt
// as reported by the caller. An attempt identity is opaque.
type WithinReading struct {
	State        string // "present", "null", or "not-fetched"
	Value        *big.Rat
	Attempt      string
	AttemptKnown bool
}

func checkWithin(read func(string) (WithinReading, error), valueID, highID string, highAsZero bool, decide func(*big.Rat, *big.Rat) (bool, error)) (Result, string, error) {
	if read == nil {
		return "", "", fmt.Errorf("within needs an attribute reader")
	}
	value, reason, err := withinReadNumber(read, valueID, false)
	if err != nil {
		return "", "", err
	}
	if reason != "" {
		return Undecided, reason, nil
	}
	high, reason, err := withinReadNumber(read, highID, highAsZero)
	if err != nil {
		return "", "", err
	}
	if reason != "" {
		return Undecided, reason, nil
	}
	if !value.AttemptKnown || !high.AttemptKnown {
		return Undecided, "read-attempt-unknown", nil
	}
	if value.Attempt != high.Attempt {
		return "", "", fmt.Errorf("within cannot mix read attempts for %s and %s", valueID, highID)
	}
	satisfied, err := decide(value.Value, high.Value)
	switch {
	case err != nil:
		return "", "", err
	case satisfied:
		return Satisfied, "", nil
	default:
		return NotSatisfied, "", nil
	}
}

func withinReadNumber(read func(string) (WithinReading, error), attribute string, absentAsZero bool) (WithinReading, string, error) {
	r, err := read(attribute)
	if err != nil {
		return WithinReading{}, "", fmt.Errorf("within cannot read %s: %w", attribute, err)
	}
	switch {
	case r.State == "present" && r.Value != nil:
		r.Value = new(big.Rat).Set(r.Value)
		return r, "", nil
	case r.State == "null" && r.Value == nil:
		if absentAsZero {
			r.Value = new(big.Rat)
			return r, "", nil
		}
		return r, "value-null", nil
	case r.State == "not-fetched" && r.Value == nil:
		return r, "value-not-fetched", nil
	default:
		return WithinReading{}, "", fmt.Errorf("within received an invalid reading of %s in state %q", attribute, r.State)
	}
}
