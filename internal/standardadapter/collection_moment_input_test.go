package standardadapter

import (
	"testing"
	"time"

	"tei/internal/database/persistence"
)

// A stored moment outside the years 1..9999 is compared, but a caller still
// cannot write one, whether it is stated as text or as a time.Time.
func TestACallerCannotWriteAMomentOutsideTheYears(t *testing.T) {
	column := persistence.ColumnMapping{Attribute: "school.enrollment.recorded_at", Storage: persistence.StorageDateTimeTZ}
	for _, raw := range []any{
		time.Date(1, 1, 1, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60)),
		time.Date(10000, 1, 2, 0, 0, 0, 0, time.UTC),
		"0001-01-01T00:00:00+09:00",
	} {
		if bound, err := bindDeclaredValue(column, raw); err == nil {
			t.Errorf("%v was bound as %v", raw, bound)
		}
	}
	bound, err := bindDeclaredValue(column, time.Date(2026, 12, 1, 9, 0, 0, 1000, time.FixedZone("JST", 9*60*60)))
	if err != nil || bound != "2026-12-01T00:00:00.000001Z" {
		t.Errorf("an ordinary moment became %v (%v)", bound, err)
	}
}
