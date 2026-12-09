package settingsop

// This file adds the refresh driver: the part that decides *when* an
// operation-owned read is due again.
//
// read.go answers two questions: what did the store hold (ReadValues), and is
// what was read still fresh enough (Judge, JudgeAll). It deliberately does not
// decide when to read next, because that depends on the caller's shape: a
// long-running server re-reads on a ticker, a request handler re-reads per
// operation, and a one-shot process reads once.
//
// This file supplies the decision, not the timer. A driver that owns a clock
// and a goroutine is a Host concern: it would need to know the process model,
// the shutdown path, and the supervision the Host provides, and none of those
// belong in a package whose whole promise is that it does not run anything.
//
// What is here:
//
//   - DueFor reports when the next read of one sheet is due, given the design's
//     mode and the time of the last read.
//   - DueAll reports the earliest due time across every sheet, so a caller that
//     owns one ticker can serve all of them.
//   - FreshnessFor answers what a caller should do with a value it is holding:
//     use it, re-read it, or refuse the operation.
//
// The distinction that matters: "due" is not "stale". A read at 1.5 intervals
// is due again but still serveable; a read at 2.5 intervals is not serveable at
// all. A driver that conflated the two would either refuse too often or serve a
// value the design said should be current.

import (
	"sort"
	"time"

	"tei/core/identity"
)

// Due is one sheet's next-read schedule.
type Due struct {
	Sheet identity.CanonicalID
	Mode  ReadMode
	// At is when the next read is due. It is the zero time for a mode that
	// never re-reads on its own.
	At time.Time
	// ReReads reports whether this sheet re-reads at all after the first read.
	ReReads bool
}

// Due reports when sheet's next read is due, given the time of the last read.
//
// A restart-read sheet never comes due: a restart is the only thing that changes
// it. An immediate-read sheet comes due at the start of every operation, which
// this package cannot see, so it reports ReReads=false with a note that the
// caller owns the boundary. An interval-read sheet comes due one interval after
// the read it last saw.
func DueFor(read Read, lastReadAt time.Time) Due {
	due := Due{Sheet: read.Sheet, Mode: read.Mode}
	switch read.Mode {
	case ReadModeRestart:
		// Nothing to schedule: the process lifetime is the cadence.
		return due
	case ReadModeImmediate:
		// The caller re-reads at each operation boundary; there is no wall-clock
		// schedule this package can name.
		return due
	case ReadModeInterval:
		if read.Interval <= 0 {
			// An interval mode with no positive interval is unreadable. Report
			// it as due now so a driver does not silently stop re-reading.
			due.At = lastReadAt
			due.ReReads = true
			return due
		}
		due.At = lastReadAt.Add(read.Interval)
		due.ReReads = true
		return due
	}
	return due
}

// DueAll reports the earliest due time across every read that is still
// scheduled, and the sheets due at that time.
//
// A driver with one ticker uses this: it wakes at Earliest, re-reads the sheets
// in Sheets, and asks again. Sheets with no schedule (restart, immediate) do
// not appear. An empty result means nothing re-reads on a clock.
type DueSchedule struct {
	// Earliest is the earliest due time, or the zero time when nothing is
	// scheduled.
	Earliest time.Time
	// Sheets are the sheets due at Earliest, in a stable order.
	Sheets []identity.CanonicalID
	// Unschedulable names sheets whose mode has no wall-clock cadence. They are
	// reported rather than dropped, so a driver can say why it does not poll
	// them.
	Unschedulable []identity.CanonicalID
}

// DueAll reports the next read schedule across every read in result.
func DueAll(result Result) DueSchedule {
	var schedule DueSchedule
	byTime := map[time.Time][]identity.CanonicalID{}
	for _, read := range result.Reads {
		due := DueFor(read, read.ReadAt)
		if !due.ReReads {
			schedule.Unschedulable = append(schedule.Unschedulable, read.Sheet)
			continue
		}
		byTime[due.At] = append(byTime[due.At], read.Sheet)
	}
	sort.Slice(schedule.Unschedulable, func(i, j int) bool {
		return schedule.Unschedulable[i] < schedule.Unschedulable[j]
	})
	if len(byTime) == 0 {
		return schedule
	}
	times := make([]time.Time, 0, len(byTime))
	for at := range byTime {
		times = append(times, at)
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	schedule.Earliest = times[0]
	schedule.Sheets = byTime[times[0]]
	sort.Slice(schedule.Sheets, func(i, j int) bool {
		return schedule.Sheets[i] < schedule.Sheets[j]
	})
	return schedule
}

// Disposition is what a caller should do with a value it is holding.
type Disposition string

const (
	// Use means the value is fresh; serve it.
	Use Disposition = "use"
	// ReRead means the value is past its interval but not yet exhausted: serve
	// it and re-read before the next operation, because the design's promise
	// has lapsed but the value is still the best one available.
	ReRead Disposition = "re-read"
	// Refuse means the value is exhausted. The caller must not compute with it:
	// the store has not answered for twice the declared interval, so the
	// design's promise has been broken, and continuing would be a silent
	// correctness failure.
	Refuse Disposition = "refuse"
	// ReadOnce means the mode has no cadence and the value read once is used
	// for its lifetime.
	ReadOnce Disposition = "read-once"
)

// FreshnessFor reports what a caller holding a value read at readAt should do
// at now.
//
// It is the one call a request handler makes before using an operation-owned
// value. It returns both the disposition and the report, so a caller that logs
// the decision has the age and the interval in the same place.
func FreshnessFor(read Read, now time.Time) (Disposition, StalenessReport) {
	report := Judge(read, now)
	switch {
	case report.Exhausted:
		return Refuse, report
	case read.Mode == ReadModeRestart || read.Mode == ReadModeImmediate:
		return ReadOnce, report
	case !report.Fresh:
		// Past the interval but not exhausted: keep serving, re-read soon.
		return ReRead, report
	default:
		return Use, report
	}
}

// FreshnessAll reports the disposition for every read in a result.
//
// One Refuse anywhere makes the whole disposition Refuse: a caller that
// computed a result from a mix of fresh and exhausted values would be
// publishing a number no single read supports.
func FreshnessAll(result Result, now time.Time) (Disposition, map[identity.CanonicalID]StalenessReport) {
	reports := map[identity.CanonicalID]StalenessReport{}
	worst := Use
	rank := map[Disposition]int{Use: 0, ReadOnce: 0, ReRead: 1, Refuse: 2}
	for _, read := range result.Reads {
		disposition, report := FreshnessFor(read, now)
		reports[read.Sheet] = report
		if rank[disposition] > rank[worst] {
			worst = disposition
		}
	}
	// A result with no interval-read sheets is read-once rather than use: there
	// is nothing to keep fresh, and saying "use" would imply a cadence.
	if worst == Use {
		allReadOnce := true
		for _, read := range result.Reads {
			if read.Mode == ReadModeInterval {
				allReadOnce = false
				break
			}
		}
		if allReadOnce && len(result.Reads) > 0 {
			worst = ReadOnce
		}
	}
	return worst, reports
}
