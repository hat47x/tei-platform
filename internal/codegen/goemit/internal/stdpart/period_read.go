package stdpart

import (
	"fmt"
	"time"
)

// RelationDateReading is one date of a period as a relation reader saw it.
// State is "present", "null" or "not-fetched". Day is the normalised day
// ("2006-01-02") only in the present state.
type RelationDateReading struct {
	State string
	Day   string
}

// PeriodRow is one row of a relation as a no-overlap rule reads it: the first
// and last day of its period, and the value the rule groups rows by.
type PeriodRow struct {
	Start RelationDateReading
	End   RelationDateReading
	Group RelationKeyReading
}

// OverlapTri is a three-valued answer: yes, no, or a date that was not read
// could still change it.
type OverlapTri int

const (
	OverlapTriNo OverlapTri = iota
	OverlapTriYes
	OverlapTriMaybe
)

// OverlapTriAnd is the three-valued AND the period comparison uses.
func OverlapTriAnd(a, b OverlapTri) OverlapTri {
	switch {
	case a == OverlapTriNo || b == OverlapTriNo:
		return OverlapTriNo
	case a == OverlapTriYes && b == OverlapTriYes:
		return OverlapTriYes
	default:
		return OverlapTriMaybe
	}
}

// normalizeRelationDay turns a date the database returned into the day
// ("2006-01-02") that the overlap comparison uses. A date-only value and a
// timestamp both name one day; the day is what the period is made of.
func normalizeRelationDay(text string) (string, error) {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("no-overlap received %q as a date", text)
}
