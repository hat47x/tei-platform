package stdpart

import "fmt"

// PresenceReading carries whether the caller read a value of one attribute.
// State is "present" when a value was read, "null" when the attribute was
// read and holds no value, and "not-fetched" when it was not read at all.
type PresenceReading struct {
	State string
}

// checkPresence reads one attribute and gives its state to decide. A value
// that was not read is undecided: it is never taken as "no value".
func checkPresence(read func(string) (PresenceReading, error), attribute string, decide func(present bool) bool) (Result, string, error) {
	if read == nil {
		return "", "", fmt.Errorf("presence needs an attribute reader")
	}
	r, err := read(attribute)
	if err != nil {
		return "", "", fmt.Errorf("presence cannot read %s: %w", attribute, err)
	}
	var present bool
	switch r.State {
	case "present":
		present = true
	case "null":
		present = false
	case "not-fetched":
		return Undecided, "value-not-fetched", nil
	default:
		return "", "", fmt.Errorf("presence received an invalid reading of %s in state %q", attribute, r.State)
	}
	if decide(present) {
		return Satisfied, "", nil
	}
	return NotSatisfied, "", nil
}
