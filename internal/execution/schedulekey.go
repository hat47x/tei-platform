package execution

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"tei/internal/businesscalendar"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// ErrNoScheduleKey names a plan whose key cannot be derived from a business
// date: none of the declared keys is the date its period is keyed by.
var ErrNoScheduleKey = fmt.Errorf("no declared key can be derived from a business date")

// ScheduleKey derives a run's key values from the business date the run belongs
// to, using the calendar and period the Workspace declares.
//
// This is the missing half of scheduled execution. A scheduler (the Host, cron,
// an operator) knows "the run for 2026-10"; a run plan needs the values of its
// declared keys. Nothing connected the two, so a caller had to recompute the
// fiscal year and month sequence itself, which is exactly the derivaion the
// calendar package exists to do once.
//
// derive does not decide when to run. It answers "which run does this date
// identify", which is a question about the declaration, and the answer does not
// depend on the clock: the same date, calendar and declaration give the same
// values on every machine.
//
// The derivation is refused when the Workspace does not declare what it would
// need:
//   - the plan's period (a key attribute names the date field, and the period
//     names the calendar);
//   - the period's business date, when it differs from the key attribute the
//     plan declares.
func ScheduleKey(world ir.World, plan semantic.RunPlan, date time.Time, holidays []time.Time, locale *time.Location) (map[string]string, error) {
	if locale == nil {
		// The zone decides which date a given instant is, so an unset locale
		// would make the answer depend on the host. Refuse rather than default.
		return nil, fmt.Errorf("a time zone is required to read the business date")
	}
	values := make(map[string]string, len(plan.Key))
	for _, key := range plan.Key {
		value, err := scheduleKeyFor(world, key, date, holidays, locale)
		if err != nil {
			return nil, err
		}
		values[string(key)] = value
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("run plan %s declares no key", plan.ID)
	}
	return values, nil
}

// scheduleKeyFor derives one key attribute's value.
//
// The key attribute (`sales.period.month`) is a period's business date, so the
// value is the period key of the date under the calendar that period declares.
// A key that names no declared period is refused: guessing that it is "some
// month" would put a value in the run key that no declaration supports.
func scheduleKeyFor(world ir.World, key core.CanonicalID, date time.Time, holidays []time.Time, locale *time.Location) (string, error) {
	period, err := periodForKeyAttribute(world, key)
	if err != nil {
		return "", err
	}
	calendarID, err := businesscalendar.PeriodCalendar(world, period.ID)
	if err != nil {
		return "", err
	}
	calendar, err := businesscalendar.CalendarFor(world, calendarID, holidays, locale)
	if err != nil {
		return "", err
	}
	keyValue, err := calendar.PeriodKeyFor(date)
	if err != nil {
		return "", err
	}
	if period.ClosingDay > 0 {
		// The period is half a month. A date has to be on one side of the
		// closing, and the calendar's segment rule decides which; carrying the
		// segment is what lets the run key tell the two halves apart.
		segment, err := businesscalendar.SegmentFor(date, period.ClosingDay)
		if err != nil {
			return "", err
		}
		keyValue.ClosingSegment = segment
	}
	return keyValue.String(), nil
}

// periodForKeyAttribute finds the declared period whose business date is the
// given attribute.
//
// "No period declares it" and "two periods claim it" are different answers and
// are reported differently. Collapsing them into one refusal told a caller whose
// attribute was claimed twice that nothing declared it, which sends them to look
// for a missing period instead of a conflicting one. The run key would be one of
// two different values in the second case, so it is refused rather than picked.
func periodForKeyAttribute(world ir.World, attribute core.CanonicalID) (semantic.Period, error) {
	var found semantic.Period
	var claiming []core.CanonicalID
	for _, namespace := range world.Semantics {
		for _, period := range namespace.Periods {
			if period.BusinessDate != attribute {
				continue
			}
			found = period
			claiming = append(claiming, period.ID)
		}
	}
	switch len(claiming) {
	case 0:
		return semantic.Period{}, fmt.Errorf("%w: key %s is not the business date of any declared period", ErrNoScheduleKey, attribute)
	case 1:
		return found, nil
	default:
		names := make([]string, 0, len(claiming))
		for _, id := range claiming {
			names = append(names, string(id))
		}
		sort.Strings(names)
		return semantic.Period{}, fmt.Errorf("%w: key %s is the business date of %d periods (%s); the run key would be one of %d different values",
			ErrNoScheduleKey, attribute, len(names), strings.Join(names, ", "), len(names))
	}
}
