package detaildigest

import (
	"testing"

	"tei/internal/database/persistence"
)

// TestTheMomentDigestDoesNotDependOnTheProcessZone is the decision's environment
// requirement: the digest of a set that holds a moment must be the same when the
// process runs in UTC and in JST. This is why the canonical form takes the zone
// from the value (or from the time.Time's own location) instead of asking the
// database or the process for one.
func TestTheMomentDigestDoesNotDependOnTheProcessZone(t *testing.T) {
	columns := []Column{
		{Attribute: "sales.order.order_id", Storage: persistence.StorageInt64},
		{Attribute: "sales.order.recorded_at", Storage: persistence.StorageDateTimeTZ},
	}
	row := Row{pointerOf("7"), nil}

	digests := map[string]string{}
	for _, zone := range []string{"UTC", "Asia/Tokyo"} {
		t.Setenv("TZ", zone)
		// The value states its own offset, which is what a caller does.
		row[1] = pointerOf("2026-11-30T21:00:00+09:00")
		digest, err := Of(columns, []Row{row})
		if err != nil {
			t.Fatalf("TZ=%s: %v", zone, err)
		}
		digests[zone] = digest
	}
	if digests["UTC"] != digests["Asia/Tokyo"] {
		t.Fatalf("the digest depends on the process zone: UTC=%s Asia/Tokyo=%s", digests["UTC"], digests["Asia/Tokyo"])
	}

	// A row whose moment is a NULL is digested too, and stays the same in both
	// zones: the canonical form does not invent a value for NULL.
	for _, zone := range []string{"UTC", "Asia/Tokyo"} {
		t.Setenv("TZ", zone)
		row[1] = nil
		digest, err := Of(columns, []Row{row})
		if err != nil {
			t.Fatalf("TZ=%s (NULL): %v", zone, err)
		}
		digests[zone] = digest
	}
	if digests["UTC"] != digests["Asia/Tokyo"] {
		t.Fatalf("the NULL digest depends on the process zone: UTC=%s Asia/Tokyo=%s", digests["UTC"], digests["Asia/Tokyo"])
	}
}
