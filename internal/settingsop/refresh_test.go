package settingsop_test

import (
	"testing"
	"time"

	"tei/internal/settingsop"
)

var t0 = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

// DueFor reports the next read time one interval after the last read.
func TestDueForAnIntervalSheet(t *testing.T) {
	read := settingsop.Read{
		Sheet: "sales.tax_rate", Mode: settingsop.ReadModeInterval,
		Interval: 5 * time.Minute, ReadAt: t0,
	}
	due := settingsop.DueFor(read, t0)
	if !due.ReReads {
		t.Fatal("an interval sheet does not re-read")
	}
	if !due.At.Equal(t0.Add(5 * time.Minute)) {
		t.Fatalf("due=%v, want %v", due.At, t0.Add(5*time.Minute))
	}
}

// A restart-read sheet never comes due: the process lifetime is the cadence.
func TestDueForARestartSheetNeverReReads(t *testing.T) {
	read := settingsop.Read{Sheet: "app.connection", Mode: settingsop.ReadModeRestart, ReadAt: t0}
	due := settingsop.DueFor(read, t0)
	if due.ReReads {
		t.Fatal("a restart sheet reports a re-read")
	}
	if !due.At.IsZero() {
		t.Fatalf("due=%v, want the zero time", due.At)
	}
}

// An immediate-read sheet has no wall-clock schedule: the caller owns the
// operation boundary.
func TestDueForAnImmediateSheetHasNoSchedule(t *testing.T) {
	read := settingsop.Read{Sheet: "sales.message", Mode: settingsop.ReadModeImmediate, ReadAt: t0}
	due := settingsop.DueFor(read, t0)
	if due.ReReads {
		t.Fatal("an immediate sheet reports a wall-clock re-read")
	}
}

// An interval mode with no positive interval is reported as due now, so a
// driver does not silently stop re-reading.
func TestDueForAnIntervalWithoutAPositiveInterval(t *testing.T) {
	read := settingsop.Read{Sheet: "app.tuning", Mode: settingsop.ReadModeInterval, ReadAt: t0}
	due := settingsop.DueFor(read, t0)
	if !due.ReReads {
		t.Fatal("an unreadable interval stopped re-reading")
	}
	if !due.At.Equal(t0) {
		t.Fatalf("due=%v, want it due now", due.At)
	}
}

// DueAll returns the earliest due time and the sheets due then, and reports the
// sheets with no wall-clock cadence rather than dropping them.
func TestDueAllPicksTheEarliestAndReportsUnschedulable(t *testing.T) {
	result := settingsop.Result{Reads: []settingsop.Read{
		{Sheet: "b.slow", Mode: settingsop.ReadModeInterval, Interval: 10 * time.Minute, ReadAt: t0},
		{Sheet: "a.fast", Mode: settingsop.ReadModeInterval, Interval: time.Minute, ReadAt: t0},
		{Sheet: "c.restart", Mode: settingsop.ReadModeRestart, ReadAt: t0},
		{Sheet: "d.immediate", Mode: settingsop.ReadModeImmediate, ReadAt: t0},
	}}
	schedule := settingsop.DueAll(result)
	if !schedule.Earliest.Equal(t0.Add(time.Minute)) {
		t.Fatalf("earliest=%v, want %v", schedule.Earliest, t0.Add(time.Minute))
	}
	if len(schedule.Sheets) != 1 || schedule.Sheets[0] != "a.fast" {
		t.Fatalf("sheets=%v, want [a.fast]", schedule.Sheets)
	}
	if len(schedule.Unschedulable) != 2 {
		t.Fatalf("unschedulable=%v, want two", schedule.Unschedulable)
	}
}

// Two sheets due at the same instant are both reported, in a stable order.
func TestDueAllGroupsSheetsDueTogether(t *testing.T) {
	result := settingsop.Result{Reads: []settingsop.Read{
		{Sheet: "z.same", Mode: settingsop.ReadModeInterval, Interval: time.Minute, ReadAt: t0},
		{Sheet: "a.same", Mode: settingsop.ReadModeInterval, Interval: time.Minute, ReadAt: t0},
	}}
	schedule := settingsop.DueAll(result)
	if len(schedule.Sheets) != 2 || schedule.Sheets[0] != "a.same" || schedule.Sheets[1] != "z.same" {
		t.Fatalf("sheets=%v, want both in a stable order", schedule.Sheets)
	}
}

// A result with nothing on a clock reports no earliest time.
func TestDueAllWithNothingScheduled(t *testing.T) {
	result := settingsop.Result{Reads: []settingsop.Read{
		{Sheet: "app.connection", Mode: settingsop.ReadModeRestart, ReadAt: t0},
	}}
	schedule := settingsop.DueAll(result)
	if !schedule.Earliest.IsZero() {
		t.Fatalf("earliest=%v, want the zero time", schedule.Earliest)
	}
	if len(schedule.Unschedulable) != 1 {
		t.Fatalf("unschedulable=%v", schedule.Unschedulable)
	}
}

// FreshnessFor tells a caller to use a fresh interval value.
func TestFreshnessForAFreshValueIsUse(t *testing.T) {
	read := settingsop.Read{
		Sheet: "sales.tax_rate", Mode: settingsop.ReadModeInterval,
		Interval: time.Minute, ReadAt: t0,
	}
	disposition, _ := settingsop.FreshnessFor(read, t0.Add(30*time.Second))
	if disposition != settingsop.Use {
		t.Fatalf("disposition=%q, want use", disposition)
	}
}

// Past the interval but before twice it, the value is still serveable but a
// re-read is due. This is the distinction "due is not stale".
func TestFreshnessForAPastIntervalValueIsReRead(t *testing.T) {
	read := settingsop.Read{
		Sheet: "sales.tax_rate", Mode: settingsop.ReadModeInterval,
		Interval: time.Minute, ReadAt: t0,
	}
	disposition, report := settingsop.FreshnessFor(read, t0.Add(90*time.Second))
	if disposition != settingsop.ReRead {
		t.Fatalf("disposition=%q, want re-read", disposition)
	}
	if report.Exhausted {
		t.Fatal("a value at 1.5 intervals is reported as exhausted")
	}
}

// Beyond twice the interval, the caller must not compute with the value.
func TestFreshnessForAnExhaustedValueIsRefuse(t *testing.T) {
	read := settingsop.Read{
		Sheet: "sales.tax_rate", Mode: settingsop.ReadModeInterval,
		Interval: time.Minute, ReadAt: t0,
	}
	disposition, report := settingsop.FreshnessFor(read, t0.Add(3*time.Minute))
	if disposition != settingsop.Refuse {
		t.Fatalf("disposition=%q, want refuse", disposition)
	}
	if !report.Exhausted {
		t.Fatal("the report does not say exhausted")
	}
}

// A restart-read value is used for its lifetime: there is no cadence to keep.
func TestFreshnessForARestartValueIsReadOnce(t *testing.T) {
	read := settingsop.Read{Sheet: "app.connection", Mode: settingsop.ReadModeRestart, ReadAt: t0}
	disposition, _ := settingsop.FreshnessFor(read, t0.Add(30*24*time.Hour))
	if disposition != settingsop.ReadOnce {
		t.Fatalf("disposition=%q, want read-once", disposition)
	}
}

// FreshnessAll lets one exhausted sheet make the whole result refuse: a caller
// must not publish a number no single read supports.
func TestFreshnessAllRefusesWhenAnySheetIsExhausted(t *testing.T) {
	result := settingsop.Result{Reads: []settingsop.Read{
		{Sheet: "a.fresh", Mode: settingsop.ReadModeInterval, Interval: time.Hour, ReadAt: t0},
		{Sheet: "b.stale", Mode: settingsop.ReadModeInterval, Interval: time.Minute, ReadAt: t0},
	}}
	disposition, reports := settingsop.FreshnessAll(result, t0.Add(150*time.Second))
	if disposition != settingsop.Refuse {
		t.Fatalf("disposition=%q, want refuse", disposition)
	}
	if !reports["b.stale"].Exhausted {
		t.Fatalf("reports=%+v", reports)
	}
	if reports["a.fresh"].Exhausted {
		t.Fatalf("a fresh sheet is reported as exhausted: %+v", reports["a.fresh"])
	}
}

// A result made only of restart-read sheets is read-once, not use: saying use
// would imply a cadence that does not exist.
func TestFreshnessAllOfOnlyRestartValuesIsReadOnce(t *testing.T) {
	result := settingsop.Result{Reads: []settingsop.Read{
		{Sheet: "app.connection", Mode: settingsop.ReadModeRestart, ReadAt: t0},
	}}
	disposition, _ := settingsop.FreshnessAll(result, t0.Add(time.Hour))
	if disposition != settingsop.ReadOnce {
		t.Fatalf("disposition=%q, want read-once", disposition)
	}
}

// An empty result is use: there is nothing to refuse.
func TestFreshnessAllOfNothingIsUse(t *testing.T) {
	disposition, reports := settingsop.FreshnessAll(settingsop.Result{}, t0)
	if disposition != settingsop.Use {
		t.Fatalf("disposition=%q, want use", disposition)
	}
	if len(reports) != 0 {
		t.Fatalf("reports=%+v", reports)
	}
}
