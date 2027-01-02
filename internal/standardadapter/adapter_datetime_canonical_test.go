package standardadapter

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/failure"
	"tei/internal/saveunit"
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
	// The refusal comes before any statement, so no entrance may call its effect unknown.
	_, err := expectedAdapterValue(dateColumn, "05/11/2026")
	if refused, ok := failure.AsFailure(fmt.Errorf("bind: %w", err)); !ok || refused.Kind() != failure.BusinessRejection || refused.HasEffectUnknown() {
		t.Fatalf("the refusal is not classified as a business rejection: %v", err)
	}
	for _, column := range []persistence.ColumnMapping{dateColumn, momentColumn} {
		_, err := canonicalAdapterValue(column, "secret-date-probe")
		if refused, ok := failure.AsFailure(err); !ok || strings.Contains(err.Error()+refused.FailureMessage(), "secret-date-probe") {
			t.Fatalf("the refusal of %s carries the value: %v", column.Column, err)
		}
	}
	// A day is compared in the forms it is read back in; writing stays strict.
	for sent, want := range map[any]string{
		"2026-11-05": "2026-11-05", "2026-11-05T00:00:00Z": "2026-11-05", "10000-01-02T00:00:00Z": "10000-01-02",
		"infinity": "infinity", time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC): "2026-11-05",
	} {
		if got, err := expectedAdapterValue(dateColumn, sent); err != nil || got != want {
			t.Fatalf("expected day %v became %#v (%v), want %q", sent, got, err, want)
		}
	}
	for _, sent := range []string{"2026-11-05T00:00:00Z", "10000-01-02", "infinity"} {
		if _, err := canonicalAdapterValue(dateColumn, sent); err == nil {
			t.Fatalf("%q was accepted for writing", sent)
		}
	}
	// A typed day is held to the writable years; a stored one is still compared.
	for _, year := range []int{0, 10000} {
		day := time.Date(year, 1, 2, 0, 0, 0, 0, time.UTC)
		if _, err := canonicalAdapterValue(dateColumn, day); err == nil {
			t.Fatalf("a typed day of year %d was accepted for writing", year)
		}
		if got, err := expectedAdapterValue(dateColumn, day); err != nil || got != day {
			t.Fatalf("a stored day of year %d became %#v (%v) as an expectation", year, got, err)
		}
	}
	// PostgreSQL stores no day after this one, so comparing it can only fail there.
	last := time.Date(saveunit.LastStoredYear, 12, 31, 0, 0, 0, 0, time.UTC)
	if got, err := expectedAdapterValue(dateColumn, last); err != nil || got != last {
		t.Fatalf("the last stored day became %#v (%v) as an expectation", got, err)
	}
	for _, sent := range []any{last.AddDate(0, 0, 1), "5874898-01-01", "5874898-01-01T00:00:00Z"} {
		if got, err := expectedAdapterValue(dateColumn, sent); !failure.IsBusinessRejection(err) || strings.Contains(err.Error(), "5874898") {
			t.Fatalf("%v became %#v (%v), want a business rejection without the value", sent, got, err)
		}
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

	// #9447: a stored moment before the years a caller may write still has a
	// canonical text for comparison; the same time.Time must not pass as a value
	// to write. A text moment outside the years is refused for comparison too.
	oldMoments := []time.Time{
		time.Date(0, 12, 31, 15, 0, 0, 0, time.UTC),
		time.Date(-1, 1, 2, 0, 0, 0, 0, time.UTC),
		time.Date(10000, 1, 2, 0, 0, 0, 0, time.UTC),
	}
	for _, instant := range oldMoments {
		if _, err := canonicalAdapterValue(momentColumn, instant); err == nil {
			t.Fatalf("a written moment outside the years was accepted: %v", instant)
		}
		got, err := expectedAdapterValue(momentColumn, instant)
		if err != nil {
			t.Fatalf("an expected stored moment outside the years was refused: %v: %v", instant, err)
		}
		if expectedTime, ok := got.(time.Time); !ok || !expectedTime.Equal(instant) {
			t.Fatalf("expected moment %v became %#v, want the same time.Time", instant, got)
		}
	}
	for _, text := range []string{"0001-01-01T00:00:00+09:00", "9999-12-31T23:59:59-09:00"} {
		if _, err := expectedAdapterValue(momentColumn, text); err == nil {
			t.Fatalf("a text moment outside the UTC years was accepted as an expectation: %q", text)
		}
	}
	if got, err := expectedAdapterValue(momentColumn, "9999-12-31T23:59:59Z"); err != nil || got != "9999-12-31T23:59:59.000000Z" {
		t.Fatalf("the last in-range moment became %#v (%v)", got, err)
	}
	for _, instant := range []time.Time{time.Date(1, 1, 2, 0, 0, 0, 0, time.UTC), time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)} {
		if _, err := canonicalAdapterValue(momentColumn, instant); err != nil {
			t.Fatalf("an in-range moment was refused for writing: %v: %v", instant, err)
		}
	}
}
