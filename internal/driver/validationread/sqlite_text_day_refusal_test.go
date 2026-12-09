package validationread_test

import (
	"testing"

	"tei/internal/semantic"
)

// SQLite's realization policy declares a day column as TEXT, and SQLite is
// dynamically typed: a TEXT column accepts any string, including a moment. It
// does not refuse one. Measured on modernc.org/sqlite in `:memory:`:
//
//	CREATE TABLE orders (ordered_on TEXT);
//	INSERT INTO orders (ordered_on) VALUES ('2026-03-31');         -- accepted
//	INSERT INTO orders (ordered_on) VALUES ('2026-03-31T23:30:00Z'); -- also accepted
//
// So the database is not where the day/moment distinction is enforced on that
// provider. It is enforced by the reader: ParseCalendarDate takes a calendar
// day written as YYYY-MM-DD and nothing else. This file pins that, because it
// is the reason a SQLite TEXT day column does not silently read a moment as a
// day. Without the refusal, the row whose value is a moment would answer a
// rule about days from a value that has a time of day.
//
// The expected answers are written from the rule ("a calendar date is
// YYYY-MM-DD and nothing else"), not from the reader's branch list.
func TestADayColumnRefusesEverythingThatIsNotACalendarDay(t *testing.T) {
	cases := []struct {
		value   string
		refused bool
	}{
		{"2026-03-31", false},
		{"2024-02-29", false},          // a leap day the calendar has
		{"2026-03-31T23:30:00Z", true}, // a moment, which SQLite accepts into TEXT
		{"2026-03-31 23:30:00", true},  // a moment written with a space
		{"2026-03-31T00:00:00Z", true}, // even a midnight moment is a moment
		{"2026-3-31", true},            // missing leading zero
		{"2026-02-30", true},           // a day the calendar does not have
		{"2026-03-31 ", true},          // trailing space
		{"2026-03-31\n", true},         // trailing newline
		{"2026-03-31T", true},          // a bare T
		{"", true},                     // nothing
		{"not a date", true},           // text
	}
	for _, c := range cases {
		_, err := semantic.ParseCalendarDate(c.value)
		if c.refused && err == nil {
			t.Errorf("%q was read as a calendar day; it is not YYYY-MM-DD", c.value)
		}
		if !c.refused && err != nil {
			t.Errorf("%q is a calendar day but was refused: %v", c.value, err)
		}
	}
}

// TestAYearIsNotZero pins the one calendar date the reader refuses by year:
// parsing "0000-01-01" is a valid Go date but not a day TEI names.
func TestAYearIsNotZero(t *testing.T) {
	if _, err := semantic.ParseCalendarDate("0000-01-01"); err == nil {
		t.Fatal("year zero was read as a calendar day")
	}
}
