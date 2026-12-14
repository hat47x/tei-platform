package workspace

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDerivationDistinguishesDateErrorsFromUndecided(t *testing.T) {
	loaded, err := Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatal(err)
	}
	var table DecisionTable
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == "governance.exception_coverage" {
			table = candidate
			break
		}
	}
	// Isolate the period derivation so approval and cancellation rules can evolve independently.
	var period []DecisionDerivation
	for _, d := range table.Derivations {
		if d.Input == "exception_in_period" {
			period = append(period, d)
		}
	}
	if len(period) != 1 || len(period[0].Rules) != 2 {
		t.Fatalf("want two period rules, got %+v", period)
	}
	table.Derivations = period
	cases := []struct {
		name, start, end, day string
		omitDay               bool
		want, errorAttribute  string
	}{
		{name: "inside", start: "2026-04-01", end: "2026-06-30", day: "2026-05-01", want: "true"},
		{name: "unread", start: "2026-04-01", end: "2026-06-30", omitDay: true},
		{name: "null", start: "2026-04-01", end: "2026-06-30"},
		{name: "invalid day", start: "2026-04-01", end: "2026-06-30", day: "2026-02-30", errorAttribute: "governance.exception.evaluated_on"},
		{name: "error before false", start: "2026-02-30", end: "2026-04-30", day: "2026-05-01", errorAttribute: "governance.exception.valid_from"},
		{name: "false before unread invalid value", start: "2026-06-01", end: "2026-02-30", day: "2026-05-01", want: "false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := Record{
				"governance.exception.valid_from": tc.start,
				"governance.exception.valid_to":   tc.end,
			}
			if !tc.omitDay {
				record["governance.exception.evaluated_on"] = tc.day
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if tc.errorAttribute != "" {
				if err == nil || !strings.Contains(err.Error(), "exception_in_period") || !strings.Contains(err.Error(), tc.errorAttribute) {
					t.Fatalf("values=%v derived=%+v err=%v, want named evaluation error for %s", values, derived, err, tc.errorAttribute)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, filled := values["exception_in_period"]
			if got != tc.want || filled != (tc.want != "") {
				t.Fatalf("values=%v, want %q (empty means undecided)", values, tc.want)
			}
			if tc.want == "" && derivedInput(t, derived, "exception_in_period").Undecided == "" {
				t.Fatal("undecided without a reason")
			}
		})
	}
}
