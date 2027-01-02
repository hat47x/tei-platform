package saveunit

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/failure"
)

// A date field is canonicalized before PostgreSQL can read it under the
// connection's DateStyle; the key path keeps its prior spelling acceptance.
func TestADateFieldIsCanonicalizedBeforeTheDateStyleSeesIt(t *testing.T) {
	dateColumn := persistence.ColumnMapping{Attribute: core.MustCanonicalID("probe.due_on"), Column: "due_on", Storage: persistence.StorageDate}

	if _, err := postgresFieldValue(dateColumn, "05/11/2026"); err == nil {
		t.Fatalf("ambiguous date was accepted as a field value")
	}
	_, refusedErr := postgresFieldValue(dateColumn, "secret-date-probe")
	if !failure.IsBusinessRejection(refusedErr) || strings.Contains(refusedErr.Error(), "secret-date-probe") {
		t.Fatalf("a refused day is not a business rejection that leaves the value out: %v", refusedErr)
	}
	got, err := postgresFieldValue(dateColumn, "2026-11-05")
	if err != nil || got != "2026-11-05" {
		t.Fatalf("ISO date field value = %#v (%v), want 2026-11-05", got, err)
	}
	// The page format is a stored-value rendering, not a writable spelling:
	// writing stays strict. Only the expectation below compares it as stored.
	for _, notWritable := range []string{"2026-11-05T00:00:00Z", "10000-01-02T00:00:00Z", "infinity"} {
		if _, err := postgresFieldValue(dateColumn, notWritable); err == nil {
			t.Fatalf("a field value outside the writable spelling was accepted: %q", notWritable)
		}
	}
	// The key path deliberately stays as it was; do not silently change the
	// accepted spelling of a primary-key value.
	keyValue, err := postgresValue(dateColumn, "05/11/2026")
	if err != nil || keyValue != "05/11/2026" {
		t.Fatalf("key path changed: value=%#v err=%v, want unchanged 05/11/2026", keyValue, err)
	}
	momentColumn := persistence.ColumnMapping{Attribute: core.MustCanonicalID("probe.seen_at"), Column: "seen_at", Storage: persistence.StorageDateTimeTZ}
	if _, err := postgresFieldValue(momentColumn, "2026-11-05T09:00:00"); err == nil {
		t.Fatalf("zone-less moment was accepted as a field value")
	}
	gotMoment, err := postgresFieldValue(momentColumn, "2026-11-05T09:00:00Z")
	if err != nil || gotMoment != "2026-11-05T09:00:00.000000Z" {
		t.Fatalf("offset moment = %#v (%v), want canonical text", gotMoment, err)
	}

	// An expectation is compared with the stored day. A day outside the
	// writable range, and infinity, must still be comparable so that a caller
	// can correct a row that already holds it; an ambiguous spelling is still
	// refused before it reaches the connection's DateStyle.
	for sent, want := range map[string]string{
		"2026-11-05": "2026-11-05", "2026-11-05T00:00:00Z": "2026-11-05",
		"10000-02-29T00:00:00Z": "10000-02-29", "5874897-12-31": "5874897-12-31", "infinity": "infinity", "-infinity": "-infinity",
	} {
		got, err := postgresExpectedValue(dateColumn, sent)
		if err != nil || got != want {
			t.Fatalf("stored date expectation %q became %#v (%v), want %q", sent, got, err, want)
		}
	}
	for _, sent := range []string{
		"05/11/2026", "2026-99-99", "2026-02-29", "10001-02-29", "0000-01-01", "02026-11-05",
		"2026-11-05T00:00:00+09:00", "2026-11-05T09:00:00Z", "infinityT00:00:00Z",
		"5874898-01-01", "99999999999999999999-01-01",
	} {
		if got, err := postgresExpectedValue(dateColumn, sent); err == nil {
			t.Fatalf("%q was accepted as a stored day: %#v", sent, got)
		}
	}
}
