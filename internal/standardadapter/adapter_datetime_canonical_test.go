package standardadapter

import (
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

func TestADateAndAMomentValueUseTheCanonicalFormBeforeBinding(t *testing.T) {
	dateColumn := persistence.ColumnMapping{Attribute: core.MustCanonicalID("probe.due_on"), Column: "due_on", Storage: persistence.StorageDate}
	momentColumn := persistence.ColumnMapping{Attribute: core.MustCanonicalID("probe.seen_at"), Column: "seen_at", Storage: persistence.StorageDateTimeTZ}

	if got, err := canonicalAdapterValue(dateColumn, "2026-11-05"); err != nil || got != "2026-11-05" {
		t.Fatalf("ISO date became %#v (%v), want 2026-11-05", got, err)
	}
	if got, err := canonicalAdapterValue(dateColumn, time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)); err != nil || got != "2026-11-05" {
		t.Fatalf("time.Time date became %#v (%v), want 2026-11-05", got, err)
	}
	if _, err := canonicalAdapterValue(dateColumn, "05/11/2026"); err == nil {
		t.Fatalf("ambiguous date was accepted for binding")
	}
	if got, err := canonicalAdapterValue(momentColumn, "2026-11-05T09:00:00Z"); err != nil || got != "2026-11-05T09:00:00.000000Z" {
		t.Fatalf("offset moment became %#v (%v), want the canonical text", got, err)
	}
	if _, err := canonicalAdapterValue(momentColumn, "2026-11-05T09:00:00"); err == nil {
		t.Fatalf("zone-less moment was accepted for binding")
	}
	if got, err := canonicalAdapterValue(persistence.ColumnMapping{Column: "score", Storage: persistence.StorageInt64}, int64(7)); err != nil || got != int64(7) {
		t.Fatalf("another storage changed: %#v (%v)", got, err)
	}
}
