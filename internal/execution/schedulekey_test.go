package execution_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// scheduleWorld declares one calendar (fiscal year starting in April, Monday
// weeks, no holiday list) and one month period whose business date is the key
// attribute the plan names.
//
// The declaration is written here rather than taken from an existing fixture so
// the expected values below can be computed by hand from the rule. The calendar
// package labels a fiscal year by the civil year it *ends* in (its own test
// TestFiscalYearFollowsTheDeclaredStart fixes this: April 2026 is label 2027),
// so with an April start, October 2026 is the 7th month of fiscal year 2027.
func scheduleWorld(closingDay int) ir.World {
	return ir.World{Semantics: []semantic.Namespace{
		{
			ID: "sales",
			Calendars: []semantic.Calendar{{
				ID:                   "sales.fiscal",
				FiscalYearStartMonth: 4,
				WeekStarts:           "monday",
			}},
			Periods: []semantic.Period{{
				ID:           "sales.month",
				Data:         "sales.order",
				BusinessDate: "sales.order.ordered_on",
				Calendar:     "sales.fiscal",
				ClosingDay:   closingDay,
			}},
			RunPlans: []semantic.RunPlan{{
				ID:         "sales.monthly_close",
				Operations: []core.CanonicalID{"sales.close"},
				Key:        []core.CanonicalID{"sales.order.ordered_on"},
				Resume:     "checkpoint",
			}},
		},
	}}
}

func tokyo(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load zone: %v", err)
	}
	return zone
}

// TestScheduleKeyDerivesTheFiscalMonthKey is the core case, with the expected
// value computed from the declared rule: an April start makes October 2026 the
// 7th month of the fiscal year labelled 2027 (the year it ends in).
func TestScheduleKeyDerivesTheFiscalMonthKey(t *testing.T) {
	plan := scheduleWorld(0).Semantics[0].RunPlans[0]
	values, err := execution.ScheduleKey(scheduleWorld(0), plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err != nil {
		t.Fatalf("schedule key: %v", err)
	}
	if got := values["sales.order.ordered_on"]; got != "2027-07" {
		t.Fatalf("key=%q; April start makes October the 7th month of fiscal 2027", got)
	}
}

// TestScheduleKeyCrossesTheFiscalYearBoundary is the case a caller recomputing
// the value by hand usually gets wrong: March 2027 is the 12th month of fiscal
// 2027, not the 3rd month of 2027's own label.
func TestScheduleKeyCrossesTheFiscalYearBoundary(t *testing.T) {
	plan := scheduleWorld(0).Semantics[0].RunPlans[0]
	values, err := execution.ScheduleKey(scheduleWorld(0), plan,
		time.Date(2027, time.March, 31, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err != nil {
		t.Fatalf("schedule key: %v", err)
	}
	if got := values["sales.order.ordered_on"]; got != "2027-12" {
		t.Fatalf("key=%q; March 2027 is the 12th month of fiscal 2027", got)
	}
}

// TestScheduleKeyCarriesTheClosingSegment is the half-month case: a period that
// closes on day 20 splits each month, and the two halves must not share a key.
func TestScheduleKeyCarriesTheClosingSegment(t *testing.T) {
	plan := scheduleWorld(20).Semantics[0].RunPlans[0]
	before, err := execution.ScheduleKey(scheduleWorld(20), plan,
		time.Date(2026, time.October, 10, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err != nil {
		t.Fatalf("schedule key: %v", err)
	}
	after, err := execution.ScheduleKey(scheduleWorld(20), plan,
		time.Date(2026, time.October, 21, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err != nil {
		t.Fatalf("schedule key: %v", err)
	}
	gotBefore := before["sales.order.ordered_on"]
	gotAfter := after["sales.order.ordered_on"]
	// The day-20 closing splits October into two segments; the two dates are
	// on different sides, so the keys must differ. The exact rendering is the
	// calendar's, but "different" is the property that matters.
	if gotBefore == gotAfter {
		t.Fatalf("both sides of the closing day produced %q; the two halves must be distinguishable", gotBefore)
	}
}

// TestScheduleKeyNeedsATimeZone pins that the answer cannot depend on the host:
// without a declared zone the derivation is refused rather than defaulted.
func TestScheduleKeyNeedsATimeZone(t *testing.T) {
	plan := scheduleWorld(0).Semantics[0].RunPlans[0]
	_, err := execution.ScheduleKey(scheduleWorld(0), plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, time.UTC), nil, nil)
	if err == nil {
		t.Fatal("a derivation without a zone was accepted; the answer would depend on the host")
	}
}

// TestScheduleKeyRefusesAKeyThatIsNoBusinessDate keeps a plan whose key is not
// a period's business date from receiving a guessed value.
func TestScheduleKeyRefusesAKeyThatIsNoBusinessDate(t *testing.T) {
	world := scheduleWorld(0)
	plan := semantic.RunPlan{
		ID:         "sales.monthly_close",
		Operations: []core.CanonicalID{"sales.close"},
		Key:        []core.CanonicalID{"sales.period.month"},
	}
	_, err := execution.ScheduleKey(world, plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if !errors.Is(err, execution.ErrNoScheduleKey) {
		t.Fatalf("err=%v; want ErrNoScheduleKey", err)
	}
}

// TestScheduleKeyRefusesAnAmbiguousBusinessDate is the pair case: two periods
// claiming the same business date must not resolve to whichever came first.
//
// The message must also say the date is claimed twice. Reporting "no declared
// period has that business date" would send a reader looking for a missing
// period instead of a conflicting one, and the two answers need different fixes.
func TestScheduleKeyRefusesAnAmbiguousBusinessDate(t *testing.T) {
	world := scheduleWorld(0)
	world.Semantics[0].Periods = append(world.Semantics[0].Periods, semantic.Period{
		ID:           "sales.half",
		Data:         "sales.order",
		BusinessDate: "sales.order.ordered_on",
		Calendar:     "sales.fiscal",
	})
	plan := world.Semantics[0].RunPlans[0]
	_, err := execution.ScheduleKey(world, plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err == nil {
		t.Fatal("two periods claiming one business date resolved by declaration order")
	}
	for _, period := range []string{"sales.month", "sales.half"} {
		if !strings.Contains(err.Error(), period) {
			t.Fatalf("the refusal does not name %q, so a reader cannot find the conflict: %v", period, err)
		}
	}
	if strings.Contains(err.Error(), "not the business date of any declared period") {
		t.Fatalf("a conflict was reported as a missing period: %v", err)
	}
}

// TestScheduleKeyNamesAMissingBusinessDate is the other half of that
// distinction: a key no period governs still says so, rather than borrowing the
// conflict wording.
func TestScheduleKeyNamesAMissingBusinessDate(t *testing.T) {
	world := scheduleWorld(0)
	plan := semantic.RunPlan{
		ID:         "sales.monthly_close",
		Operations: []core.CanonicalID{"sales.close"},
		Key:        []core.CanonicalID{"sales.order.customer"},
	}
	_, err := execution.ScheduleKey(world, plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if !errors.Is(err, execution.ErrNoScheduleKey) {
		t.Fatalf("err=%v; want ErrNoScheduleKey", err)
	}
	if !strings.Contains(err.Error(), "not the business date of any declared period") {
		t.Fatalf("a missing period is not reported as missing: %v", err)
	}
}

// TestScheduleKeyRefusesAPeriodWithoutACalendar avoids falling back to another
// period's boundary when the declaration names none.
func TestScheduleKeyRefusesAPeriodWithoutACalendar(t *testing.T) {
	world := scheduleWorld(0)
	world.Semantics[0].Periods[0].Calendar = ""
	plan := world.Semantics[0].RunPlans[0]
	if _, err := execution.ScheduleKey(world, plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t)); err == nil {
		t.Fatal("a period without a calendar derived a key by falling back")
	}
}

// TestScheduleKeyFeedsTheRunKey shows the two halves meeting: the derived value
// becomes the run key, so a scheduler's date and the runner's identity agree.
func TestScheduleKeyFeedsTheRunKey(t *testing.T) {
	world := scheduleWorld(0)
	plan := world.Semantics[0].RunPlans[0]
	values, err := execution.ScheduleKey(world, plan,
		time.Date(2026, time.October, 15, 0, 0, 0, 0, tokyo(t)), nil, tokyo(t))
	if err != nil {
		t.Fatalf("schedule key: %v", err)
	}
	ordered, err := execution.KeyValuesFromInputs(plan, values)
	if err != nil {
		t.Fatalf("key values: %v", err)
	}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:      plan,
		KeyValues: ordered,
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if preflight.RunKey != "sales.monthly_close\x1f2027-07" {
		t.Fatalf("runKey=%q; the scheduler's date did not reach the run identity", preflight.RunKey)
	}
	if preflight.Action != "start" {
		t.Fatalf("action=%q", preflight.Action)
	}
}
