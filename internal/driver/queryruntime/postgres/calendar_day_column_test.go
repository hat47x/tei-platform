package postgresquery

import (
	"reflect"
	"testing"
	"time"
)

// A calendar day stored as a PostgreSQL `date` column reaches the read as a
// moment, and the view used to print it as one (`2026-03-31T00:00:00Z`).
// Decision section 7 says the reader of a calendar day receives only
// `YYYY-MM-DD` text and that the conversion belongs where the column's type is
// known, which is the runner that asks the driver for the result column types.
//
// The expectations below are written from that decision, not from the code.
func TestADateColumnIsReadAsTheDayText(t *testing.T) {
	day := time.Date(2026, time.March, 31, 0, 0, 0, 0, time.UTC)
	if got := asCalendarDayText(day); got != "2026-03-31" {
		t.Fatalf("a date column read as %#v, want the text \"2026-03-31\"", got)
	}
	// The day survives a zone: the driver may hand the moment back in the
	// machine's zone, and the text still names the calendar day.
	zoned := time.Date(2026, time.March, 31, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	if got := asCalendarDayText(zoned); got != "2026-03-31" {
		t.Fatalf("a zoned date read as %#v, want \"2026-03-31\"", got)
	}
}

// A value that is not a moment is passed through: a NULL and the text a driver
// may hand back need no conversion, and another Go type is the reader's own
// refusal to make.
func TestANonMomentValueIsPassedThrough(t *testing.T) {
	for _, value := range []any{nil, "2026-03-31", []byte("2026-03-31"), 7} {
		if got := asCalendarDayText(value); !reflect.DeepEqual(got, value) {
			t.Fatalf("value %#v became %#v; only a moment is converted", value, got)
		}
	}
}

// Only the columns the driver reports as a calendar day are converted. A
// `timestamp` column stays a moment, so the reader keeps refusing it as a day,
// and a column of another name is untouched.
func TestOnlyTheDateColumnsAreConverted(t *testing.T) {
	isDay := calendarDayColumnsByTypeName([]string{"DATE", "TIMESTAMP", "", "TIMESTAMPTZ"})
	if len(isDay) != 4 || !isDay[0] || isDay[1] || isDay[2] || isDay[3] {
		t.Fatalf("isDay=%v, want only column 0", isDay)
	}
	values := []any{
		time.Date(2026, time.March, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2026, time.March, 31, 12, 0, 0, 0, time.UTC),
		"2026-03-31",
		7,
	}
	calendarDayValues(values, isDay)
	if values[0] != "2026-03-31" {
		t.Fatalf("the date column became %#v", values[0])
	}
	if _, ok := values[1].(time.Time); !ok {
		t.Fatalf("the timestamp column became %#v; a moment must stay a moment", values[1])
	}
	if values[2] != "2026-03-31" {
		t.Fatalf("the text column became %#v", values[2])
	}
	if values[3] != 7 {
		t.Fatalf("the number column became %#v", values[3])
	}
}
