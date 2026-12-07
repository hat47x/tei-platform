package validationeval_test

import (
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The shipped day comparisons read the name `open` for a bound that was never
// set (decision section 8.7). The name means the same thing for both — the
// declaration imposes nothing — but the DAY it denotes has to differ, because
// the comparison runs in opposite directions.
//
// The lower bound (`not-before`: the day is on or after the deadline) reads
// `open` as the earliest day, so every day satisfies it. The upper bound
// (`not-after`: the day is on or before the cut-off) reads `open` as the
// latest day, so every day satisfies it too.
//
// If the upper bound read the earliest day instead, every day after it would be
// a counterexample and an open cut-off would impose exactly the constraint it
// is meant to withhold. That mistake is invisible in the code unless something
// pins it, so this test fixes both directions and the difference between them.
//
// The one-record and the row form of each bound are checked together: they read
// the same name, and a bound whose two forms disagreed would answer a record and
// its relation differently.
func TestTheShippedDayBoundsReadOpenInTheirOwnDirection(t *testing.T) {
	earliest, err := semantic.ParseCalendarDate("0001-01-01")
	if err != nil {
		t.Fatal(err)
	}
	latest, err := semantic.ParseCalendarDate("9999-12-31")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name           string
		implementation string
		want           semantic.CalendarDate
		why            string
	}{
		{
			name:           "the lower bound reads open as the earliest day",
			implementation: "tei.day.not-before", want: earliest,
			why: "the day is on or after the deadline, so the earliest deadline lets every day through",
		},
		{
			name:           "the lower bound's row form reads open as the earliest day",
			implementation: "tei.day.every-not-before", want: earliest,
			why: "the row form reads the same name as the one-record form",
		},
		{
			name:           "the upper bound reads open as the latest day",
			implementation: "tei.day.not-after", want: latest,
			why: "the day is on or before the cut-off, so the latest cut-off lets every day through",
		},
		{
			name:           "the upper bound's row form reads open as the latest day",
			implementation: "tei.day.every-not-after", want: latest,
			why: "the row form reads the same name as the one-record form",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolved, err := validationeval.ResolveImplementations(
				[]validationeval.ImplementationSelection{{Operator: "sales.bound", Implementation: tc.implementation}},
				validationeval.BuiltinImplementations(), nil)
			if err != nil {
				t.Fatalf("the shipped implementation did not resolve: %v", err)
			}
			if resolved[0].AbsentValue == nil {
				t.Fatalf("%s states no typed absence reader", tc.implementation)
			}
			value, ok := resolved[0].AbsentValue("open")
			if !ok || value == nil || value.Date == nil {
				t.Fatalf("%s did not read open as a day", tc.implementation)
			}
			if *value.Date != tc.want {
				t.Fatalf("%s read open as %s, want %s (%s)",
					tc.implementation, value.Date.String(), tc.want.String(), tc.why)
			}
			// A name the day implementations do not state is refused, so an
			// absence keeps its own reason rather than becoming a day nobody
			// declared.
			if _, ok := resolved[0].AbsentValue("zero"); ok {
				t.Fatalf("%s read a name it does not state", tc.implementation)
			}
		})
	}
}
