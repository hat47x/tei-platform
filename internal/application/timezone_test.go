package application

import (
	"strings"
	"testing"
)

func TestInstantInNamesTheOneInstantOrRefuses(t *testing.T) {
	for _, tc := range []struct{ zone, value, want string }{
		{"Asia/Tokyo", "2027-01-31T10:00", "2027-01-31T01:00:00Z"},
		{"Asia/Tokyo", "2027-01-31T10:00:05.25", "2027-01-31T01:00:05.25Z"},
		{"Asia/Tokyo", "1900-01-01T09:00", "1900-01-01T00:00:00Z"},
		{"America/New_York", "2026-03-08T01:59", "2026-03-08T06:59:00Z"},
		{"America/New_York", "2026-03-08T02:30", ""}, // skipped
		{"America/New_York", "2026-03-08T03:00", "2026-03-08T07:00:00Z"},
		{"America/New_York", "2026-11-01T00:59", "2026-11-01T04:59:00Z"},
		{"America/New_York", "2026-11-01T01:30", ""}, // twice
		{"America/New_York", "2026-11-01T02:00", "2026-11-01T07:00:00Z"},
		{"Asia/Tokyo", "2027-01-31T10:00:00-05:00", "2027-01-31T10:00:00-05:00"},
		{"Asia/Tokyo", "2027-01-31", "2027-01-31"},
		{"Asia/Tokyo", "", ""},
	} {
		got, err := InstantIn(tc.zone, tc.value)
		if refused := tc.want == "" && tc.value != ""; got != tc.want || (err != nil) != refused {
			t.Errorf("%s %s = %q, %v; want %q", tc.zone, tc.value, got, err, tc.want)
		}
		// The entrance returns the reason to the caller, so it never repeats the value.
		if err != nil && strings.Contains(err.Error(), tc.value) {
			t.Errorf("%s %s: %v repeats the value", tc.zone, tc.value, err)
		}
	}
}
