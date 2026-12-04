package validation

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A native boolean column arrived after the date-vs-number check was written
// (main c5e5a564). A calendar date is not a truth either, and the reader refuses
// a bool for a date input, so the same refusal has to name `boolean`: without
// this the pair validated and then failed at the read, which is the shape
// #4359 was filed for. The expectation is written from the rule ("a day is not a
// truth"), not from the validator's branch list.
func TestACalendarDateIsNotStoredAsABoolean(t *testing.T) {
	cases := []struct {
		name    string
		typ     core.CanonicalID
		storage persistence.StorageType
		refused bool
	}{
		{"a date as a boolean", "std.date", persistence.StorageBoolean, true},
		{"an alias of a date as a boolean", "organization.business_day", persistence.StorageBoolean, true},
		{"a moment as a boolean", "std.datetime", persistence.StorageBoolean, false},
		{"a text as a boolean", "std.text", persistence.StorageBoolean, false},
		{"a truth as a boolean", "std.boolean", persistence.StorageBoolean, false},
		{"a date as a date column", "std.date", persistence.StorageDate, false},
	}
	for _, c := range cases {
		world := membershipWorld(c.typ, c.storage)
		count := 0
		for _, code := range codes(world) {
			if code == calendarDateStoredAsNumberNamedForBooleanTest {
				count++
			}
		}
		want := 0
		if c.refused {
			want = 1
		}
		if count != want {
			t.Errorf("%s: reported %d times, want %d; all codes: %v", c.name, count, want, codes(world))
		}
	}
}

// calendarDateStoredAsNumberNamedForBooleanTest repeats the constant under this
// name so the test reads as the pair it is about; the code itself is one, and
// the validator names it once.
const calendarDateStoredAsNumberNamedForBooleanTest = calendarDateStoredAsNumber
