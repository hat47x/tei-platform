package numbering

import "testing"

// The declared values are what a row or a generated part writes, so their
// spelling is pinned (#4032, #5798).
func TestDeclaredValuesAreCovered(t *testing.T) {
	for got, want := range map[string]string{
		string(OverflowStop): "stop",
		string(GapsAllowed):  "allowed", string(GapsNotAllowed): "not-allowed",
		string(ResetNever): "never", string(ResetYearly): "yearly",
		string(ResetMonthly): "monthly", string(ResetDaily): "daily",
		string(DatePartYear): "year", string(DatePartMonth): "month", string(DatePartDay): "day",
	} {
		if got != want {
			t.Errorf("value %q want %q", got, want)
		}
	}
}
