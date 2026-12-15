// Code generated part of the Go target standard library.
package stdpart

import (
	"fmt"
	"time"
)

// RelationDateReading is one date of a period or one day of a relation as a
// reader saw it. State is "present", "null" or "not-fetched". Day is the
// normalised day ("2006-01-02") only in the present state.
type RelationDateReading struct {
	State string
	Day   string
}

// normalizeRelationDay accepts a calendar day or the driver's timestamp at
// midnight in its own zone, just as the view does. Do not move it to UTC or
// discard a time of day to manufacture a date.
func normalizeRelationDay(text string) (string, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02"} {
		if parsed, err := time.Parse(layout, text); err == nil {
			if parsed.Hour() != 0 || parsed.Minute() != 0 || parsed.Second() != 0 || parsed.Nanosecond() != 0 {
				return "", fmt.Errorf("the value has a time of day; a calendar date has none")
			}
			// The semantic calendar date contract excludes year zero, even
			// though time.Parse accepts it.
			if parsed.Year() == 0 {
				return "", fmt.Errorf("the reader received %q as a date", text)
			}
			return parsed.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("the reader received %q as a date", text)
}
