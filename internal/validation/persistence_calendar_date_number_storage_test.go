package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A calendar date has no day when it is stored as a number. `20260401` and
// `2026-04-01` are the same date only in a convention the column does not state,
// and the reader of the column cannot tell which convention a record was written
// in: the same row would read as a day in one program and not in another. The
// storage that keeps the day is varchar or text, in the form YYYY-MM-DD, and the
// diagnostic names it.
//
// Measured before this check: a Workspace that stored a `std.date` attribute as
// `decimal` validated, and the read then failed with VIEW_EXECUTION_FAILED
// instead of naming the declaration at its own position (#4359).
const calendarDateStoredAsNumber = "PERSISTENCE_CALENDAR_DATE_STORED_AS_NUMBER"

// The cases are written from the rule, not from the validator: a calendar date
// is stored as a text that spells the day, never as a number, and a moment in
// time and a text are neither a calendar date nor stored as a number.
func TestACalendarDateIsNotStoredAsANumber(t *testing.T) {
	cases := []struct {
		name    string
		typ     core.CanonicalID
		storage persistence.StorageType
		refused bool
	}{
		{"a date as a decimal", "std.date", persistence.StorageDecimal, true},
		{"a date as an integer", "std.date", persistence.StorageInt64, true},
		{"a date as json", "std.date", persistence.StorageJSON, true},
		{"an alias of a date as a decimal", "organization.business_day", persistence.StorageDecimal, true},
		{"an alias of an alias of a date as an integer", "organization.closing_day", persistence.StorageInt64, true},
		{"a date as a day", "std.date", persistence.StorageDate, false},
		{"a date as varchar", "std.date", persistence.StorageVarchar, false},
		{"a date as a date column", "std.date", persistence.StorageDate, false},
		{"a date as text", "std.date", persistence.StorageText, false},
		{"a moment as a moment", "std.datetime", persistence.StorageDateTimeTZ, false},
		{"a moment as a decimal", "std.datetime", persistence.StorageDecimal, false},
		{"a text as a decimal", "std.text", persistence.StorageDecimal, false},
	}
	for _, c := range cases {
		world := membershipWorld(c.typ, c.storage)
		count := 0
		for _, code := range codes(world) {
			if code == calendarDateStoredAsNumber {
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

// The message names the attribute, the storage it found, and the storage that
// keeps the day, so the author can fix the declaration without running a read.
func TestTheCalendarDateNumberMessageSaysWhatToWriteInstead(t *testing.T) {
	var message string
	for _, d := range Validate(membershipWorld("std.date", persistence.StorageDecimal)) {
		if d.Code == calendarDateStoredAsNumber {
			message = d.Message
		}
	}
	if message == "" {
		t.Fatal("the diagnostic was not reported")
	}
	for _, part := range []string{
		"org_store.membership", "organization.membership.starts_on", "decimal",
		"date", "varchar", "text", "YYYY-MM-DD", "std.datetime",
	} {
		if !strings.Contains(message, part) {
			t.Errorf("the message does not name %q: %s", part, message)
		}
	}
}
