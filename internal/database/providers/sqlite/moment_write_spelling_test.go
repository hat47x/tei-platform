package sqlite_test

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// SQLite's realization policy declares `datetime-tz` as TEXT, and nothing
// normalizes the spelling on write. Measured on modernc.org/sqlite in
// `:memory:`:
//
//	bind a time.Time         -> "2026-03-31 12:34:56 +0000 UTC"  (Go String())
//	bind the same in +09:00  -> "2026-03-31 21:34:56 +0900 JST"
//	bind "2026-03-31T12:34:56Z" -> stored as written
//
// So one instant can land in a moment column under several spellings, and the
// zone's NAME becomes part of the stored text. There is no moment reader in TEI
// (a moment is `kindOther`), so a rule that reads this column as `any` compares
// spellings rather than instants.
//
// This test pins the behaviour so a change that starts normalizing is noticed,
// and so the limit is written down where the driver's behaviour lives rather
// than only in a design document.
func TestABoundTimeIsStoredInGoStringForm(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE TABLE probe (ordered_at TEXT)`); err != nil {
		t.Fatal(err)
	}

	instant := time.Date(2026, 3, 31, 12, 34, 56, 0, time.UTC)
	// The expected stored text is written from what the driver does, measured,
	// not from what the code would like it to do.
	cases := []struct {
		name  string
		value any
		want  string
	}{
		{"time.Time in UTC", instant, "2026-03-31 12:34:56 +0000 UTC"},
		{"time.Time in +09:00", instant.In(time.FixedZone("JST", 9*3600)), "2026-03-31 21:34:56 +0900 JST"},
		{"a caller's RFC3339 string", instant.Format(time.RFC3339), "2026-03-31T12:34:56Z"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := db.Exec(`DELETE FROM probe`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, c.value); err != nil {
				t.Fatal(err)
			}
			var stored string
			if err := db.QueryRow(`SELECT ordered_at FROM probe`).Scan(&stored); err != nil {
				t.Fatal(err)
			}
			if stored != c.want {
				t.Errorf("stored %q, want %q", stored, c.want)
			}
		})
	}
}

// TestAMomentColumnHoldsSeveralSpellingsAtOnce pins the consequence: the same
// instant, written as a time.Time and as a string, is two different values to
// SQLite, and its text ordering is not the instant's ordering.
func TestAMomentColumnHoldsSeveralSpellingsAtOnce(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := db.Exec(`CREATE TABLE probe (ordered_at TEXT)`); err != nil {
		t.Fatal(err)
	}
	instant := time.Date(2026, 3, 31, 12, 34, 56, 0, time.UTC)
	for _, value := range []any{instant, instant.Format(time.RFC3339)} {
		if _, err := db.Exec(`INSERT INTO probe (ordered_at) VALUES (?)`, value); err != nil {
			t.Fatal(err)
		}
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(DISTINCT ordered_at) FROM probe`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("one instant produced %d distinct stored values, want 2", count)
	}

	// Text order is not instant order: the Go form sorts before the RFC3339
	// form because a space sorts before 'T'.
	var first string
	if err := db.QueryRow(`SELECT ordered_at FROM probe ORDER BY ordered_at LIMIT 1`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if first != "2026-03-31 12:34:56 +0000 UTC" {
		t.Errorf("ORDER BY put %q first; a space sorts before 'T'", first)
	}
}
