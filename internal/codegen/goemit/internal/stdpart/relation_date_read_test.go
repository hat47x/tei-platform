package stdpart

import "testing"

func TestNormalizeRelationDayRequiresAWholeDay(t *testing.T) {
	for _, text := range []string{"2026-04-01", "2026-04-01T00:00:00Z", "2026-04-01T00:00:00+09:00"} {
		// Moving midnight in Japan to UTC would change the day to March 31.
		if day, err := normalizeRelationDay(text); err != nil || day != "2026-04-01" {
			t.Errorf("%q: day=%q err=%v, want April 1", text, day, err)
		}
	}
	for _, text := range []string{
		"2026-04-01T09:00:00+09:00", // midnight UTC, not midnight in the supplied zone
		"2026-04-01T00:01:00Z",
		"2026-04-01T00:00:01Z",
		"2026-04-01T00:00:00.000000001Z",
		"0000-01-01",
		"0000-01-01T00:00:00Z",
	} {
		if day, err := normalizeRelationDay(text); err == nil || day != "" {
			t.Errorf("%q: expected no day and an error, got day=%q err=%v", text, day, err)
		}
	}
}
