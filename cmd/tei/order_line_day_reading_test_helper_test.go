package main

import (
	"database/sql"
	"testing"
)

// The real-PostgreSQL tests of `cmd/tei` check the day they seeded before they
// check what the product read. Two readings had grown up for the same
// `shipped_on date` column: one scanned `shipped_on` straight into a
// `time.Time` and formatted it in Go, and one turned the column into text with
// `to_char(shipped_on, 'YYYY-MM-DD')` and scanned that into a `sql.NullString`.
// Both pass, but a column read two ways is a column that gets fixed twice
// (measured before this helper: `to_char` scanned into a `time.Time` failed on
// two tests while the others kept working).
//
// This helper owns the one reading: the Query returns the `date` column itself,
// the scan takes `sql.NullTime` so a row that holds no day is a NULL rather than
// a zero moment, and the day is printed as YYYY-MM-DD here. The SQL holds no
// formatting, so the day the database stores is the day the test compares.
//
// A test states the order, the lines, and the days it seeded:
//
//	want := []sql.NullString{{String: "2026-03-31", Valid: true}, {}, …}
//	got := readOrderLineDays(t, db, 1001, []int64{1, 2, 3})
//	for i := range want {
//		if got[i] != want[i] { … }
//	}
func readOrderLineDays(t *testing.T, db *sql.DB, orderLines []int64) []sql.NullString {
	t.Helper()
	days := make([]sql.NullString, 0, len(orderLines))
	for _, orderLine := range orderLines {
		var day sql.NullTime
		// The seeds number every line of every order uniquely, so the line names
		// the row: naming the order as well would let a call site state the
		// wrong one.
		if err := db.QueryRow(`select shipped_on from public.order_lines
			where order_line_id = $1`, orderLine).Scan(&day); err != nil {
			t.Fatalf("cannot read the seeded day of line %d: %v", orderLine, err)
		}
		if !day.Valid {
			days = append(days, sql.NullString{})
			continue
		}
		days = append(days, sql.NullString{String: day.Time.Format("2006-01-02"), Valid: true})
	}
	return days
}

// readOrderLineDay reads one line's seeded day, for a test that checks one row
// at a time.
func readOrderLineDay(t *testing.T, db *sql.DB, orderLine int64) sql.NullString {
	t.Helper()
	return readOrderLineDays(t, db, []int64{orderLine})[0]
}
