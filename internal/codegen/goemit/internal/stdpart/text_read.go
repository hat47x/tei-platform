// Code generated part of the Go target standard library.
package stdpart

import "fmt"

// TextReading is one text of a relation as a reader saw it. State is "present"
// when a text was read, "null" when the column was read and holds no value, and
// "not-fetched" when it was not read at all. Text holds the text only in the
// present state: the empty text is a text the reader read.
type TextReading struct {
	State string
	Text  string
}

// CheckTextReading reports a reading that contradicts itself or names a state
// the text comparisons do not know. A present row carries a text (which may be
// empty); a null or unread row carries none.
func CheckTextReading(reading TextReading) error {
	switch reading.State {
	case "present":
		return nil
	case "null", "not-fetched":
		if reading.Text != "" {
			return fmt.Errorf("text comparison received the %s state together with a text", reading.State)
		}
		return nil
	default:
		return fmt.Errorf("text comparison received the unknown state %q", reading.State)
	}
}
