package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// A moment in time stored as a calendar-day column is refused: the column keeps
// no time of day and no zone, so which day the record holds depends on the zone
// the write ran in. Measured on PostgreSQL 17.12: writing
// 2026-04-01T23:30:00Z into a `date` column stored 2026-04-01 in a UTC session
// and 2026-04-02 in an Asia/Tokyo session.
//
// The expectations are written from that measurement, not from the validator.
func TestAMomentIsNotStoredAsACalendarDayColumn(t *testing.T) {
	const code = "PERSISTENCE_MOMENT_STORED_AS_DATE"
	// A type that leads to std.datetime through one alias must be recognized
	// as a moment too, so the check cannot be satisfied by renaming the type.
	worldOf := func(typ core.CanonicalID, storage persistence.StorageType) ir.World {
		return membershipWorld(typ, storage)
	}
	for _, tc := range []struct {
		name    string
		typ     core.CanonicalID
		storage persistence.StorageType
		refused bool
	}{
		{"a moment as a day column", "std.datetime", persistence.StorageDate, true},
		{"an alias of a moment as a day column", "organization.registered_at", persistence.StorageDate, true},
		{"a day as a day column", "std.date", persistence.StorageDate, false},
		{"an alias of a day as a day column", "organization.closing_day", persistence.StorageDate, false},
		{"a moment as a moment", "std.datetime", persistence.StorageDateTimeTZ, false},
		{"a text as a day column", "std.text", persistence.StorageDate, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			world := worldOf(tc.typ, tc.storage)
			observed := codes(world)
			count := 0
			for _, c := range observed {
				if c == code {
					count++
				}
			}
			if tc.refused {
				if count != 1 {
					t.Fatalf("%s: %d diagnostics, want one %s: %v", tc.name, count, code, observed)
				}
				// The refusal names the attribute and both ways out, so the
				// author is sent to the declaration rather than to a read error.
				message := diagnosticMessage(t, world, code)
				for _, want := range []string{"organization.membership.starts_on", "datetime-tz", "calendar date"} {
					if !strings.Contains(message, want) {
						t.Fatalf("the refusal does not name %q: %s", want, message)
					}
				}
				return
			}
			if count != 0 {
				t.Fatalf("%s: refused although it is not a moment in a day column: %v", tc.name, observed)
			}
		})
	}
}
