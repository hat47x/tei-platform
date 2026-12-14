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

// normalizeRelationDay turns a date the database returned into the day
// ("2006-01-02") that the period and day comparisons use. A date-only value and
// a timestamp both name one day; the day is what is compared.
func normalizeRelationDay(text string) (string, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("the reader received %q as a date", text)
}
