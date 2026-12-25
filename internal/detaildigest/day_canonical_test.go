package detaildigest

import (
	"testing"
	"time"

	"tei/internal/database/persistence"
)

// TestACalendarDayHasOneCanonicalTextRegardlessOfDateFormat pins the date arm
// of the canonical form: a date is a calendar day, not the connection's
// DateStyle spelling. A time.Time (PostgreSQL) and the ISO text (SQLite) yield
// the one YYYY-MM-DD text; a SQL, DMY spelling and a day the calendar does not
// have are refused.
func TestACalendarDayHasOneCanonicalTextRegardlessOfDateFormat(t *testing.T) {
	column := Column{Attribute: "sales.order.due_on", Storage: persistence.StorageDate}
	accepted := map[string]any{
		"time.Time UTC": time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		"time.Time JST": time.Date(2026, 11, 30, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60)),
		"ISO text":      "2026-11-30",
	}
	for name, raw := range accepted {
		canonical, err := CanonicalValue(column, raw)
		if err != nil || canonical == nil || *canonical != "2026-11-30" {
			t.Fatalf("%s became %v (%v), want 2026-11-30", name, canonical, err)
		}
	}
	refused := map[string]any{
		"SQL, DMY text": "30/11/2026",
		"missing day":   "2026-02-30",
	}
	for name, raw := range refused {
		if canonical, err := CanonicalValue(column, raw); err == nil {
			t.Fatalf("%s was accepted as %v; a date cannot be guessed from another spelling or moved to a nearby day", name, canonical)
		}
	}
}
