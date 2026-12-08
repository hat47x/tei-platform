// Package settingsop reads the values a generated application's operator
// maintains at run time.
//
// A Workspace declares a settings sheet with `owner=operation` (see
// internal/syntax and internal/workspace). That declaration states the
// *structure*: each setting's name, type, whether it is required, and the
// design's initial value. It also states when a change is read (`refresh=`).
// It does not hold the current value: an operator changes that in the generated
// application's own storage, through the maintenance surface the generator
// produces.
//
// This package is the other half, and it fills the gap that environment-owned
// settings do not: an operation-owned value is *not* deployment configuration.
// It lives in the application's database, it changes while the application runs,
// and it must be read on the cadence the design declared.
//
// What this package is responsible for:
//
//  1. Turning the design's declaration into the shape a store must provide: the
//     sheet, the setting names, and the declared read cadence.
//  2. Reading the current values from a Store, and deciding whether a value read
//     is fresh enough to use.
//  3. Refusing to serve a value that is stale beyond the declared bound, rather
//     than silently continuing with an old one.
//
// What it is not:
//
//   - It is not a store. It defines the Store interface and reads through it.
//   - It is not a migration. Seeding the design's initial values into the store
//     is the migration's job, and this package does not write.
//   - It is not a type system. A value's text is returned as stated; the caller
//     checks it against the declared type with its own reader.
//   - It does not decide the transaction boundary. The caller owns when a read
//     happens; this package answers what was read and how old it is.
package settingsop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"tei/core/identity"
)

// ReadMode is the design's `refresh=` word, resolved into the three cases the
// runtime distinguishes.
type ReadMode string

const (
	// ReadModeRestart means the value is read once when the application starts.
	// A change is visible after a restart and not before.
	ReadModeRestart ReadMode = "restart"
	// ReadModeImmediate means an operation that begins after a save reads the
	// new value. No value changes in the middle of an operation.
	ReadModeImmediate ReadMode = "immediate"
	// ReadModeInterval means the value is re-read on a cadence. The interval is
	// carried alongside.
	ReadModeInterval ReadMode = "interval"
)

// StalenessReport says whether a value read is fresh enough to serve.
//
// The three cases are deliberately separate. A caller that only knew "stale or
// not" could not tell "the store is behind by one interval, keep going" from
// "the store has not answered for twice the interval, fail the operation".
type StalenessReport struct {
	// Mode is the declared read mode.
	Mode ReadMode
	// ReadAt is when the value was read.
	ReadAt time.Time
	// Age is how long ago ReadAt was, as of the caller's now.
	Age time.Duration
	// Interval is the declared interval for ReadModeInterval, and zero for the
	// other modes.
	Interval time.Duration
	// Fresh is true when the value may be served.
	Fresh bool
	// Exhausted is true when the value is older than twice the declared
	// interval. At that point the value must not be served: the caller turns
	// the operation into a technical failure rather than computing with a
	// value the design said would be current.
	Exhausted bool
}

// Setting is one operation-owned setting the runtime reads.
type Setting struct {
	Name string
	// Type is the declared semantic type, for the caller to report and check.
	Type identity.CanonicalID
	// Required means a value must be present in the store.
	Required bool
	// Initial is the design's initial value, which the migration seeds. It is
	// carried so a caller can report "still the initial value" without reading
	// the design file, and is never served as the current value.
	Initial string
	// HasInitial distinguishes "the design states no initial value" from "the
	// design states the empty text".
	HasInitial bool
	// Secret is true when the design says the value must not travel a plain
	// channel. The read side never uses it (a read returns whatever the store
	// holds); the write side refuses to store such a value through a screen,
	// because a form body is exactly the channel the design forbade.
	Secret bool
}

// Sheet is one operation-owned settings sheet, in the shape a store provides.
type Sheet struct {
	Sheet identity.CanonicalID
	// Mode is the declared read cadence.
	Mode ReadMode
	// Interval is the declared interval when Mode is ReadModeInterval.
	Interval time.Duration
	// DeclaredRefresh is the word as the design wrote it, for a diagnostic
	// that has to quote the declaration rather than the resolution.
	DeclaredRefresh string
	Settings        []Setting
}

// Store supplies one application's current operation-owned values.
//
// The interface is deliberately small and read-only. An implementation backs it
// with the generated application's own table; a generated maintenance screen
// writes through a different path that applies the design's rules. Separating
// read from write is what lets this package promise it never changes a value.
type Store interface {
	// Lookup returns the value the store currently holds for name. found is
	// false when the store holds no row for it. A row holding the empty string
	// is found, with an empty Text: the two are different statements.
	Lookup(sheet identity.CanonicalID, name string) (text string, found bool, err error)
}

// StoreFunc adapts a function to Store.
type StoreFunc func(sheet identity.CanonicalID, name string) (string, bool, error)

// Lookup implements Store.
func (f StoreFunc) Lookup(sheet identity.CanonicalID, name string) (string, bool, error) {
	return f(sheet, name)
}

// MapStore is a Store over a fixed nested map. It exists for tests and for a
// caller that has already read the rows, not as a database adapter.
type MapStore map[identity.CanonicalID]map[string]string

// Lookup implements Store. A sheet absent from the map, and a name absent from
// a sheet, are both "not found"; a name present with an empty value is found
// with the empty string.
func (m MapStore) Lookup(sheet identity.CanonicalID, name string) (string, bool, error) {
	values, ok := m[sheet]
	if !ok {
		return "", false, nil
	}
	text, ok := values[name]
	return text, ok, nil
}

// FailureCode classifies why an operation-owned value could not be served.
type FailureCode string

const (
	// FailureMissingRequired is a required setting the store holds no row for.
	FailureMissingRequired FailureCode = "missing-required"
	// FailureReadFailed is a store error. The caller must not fall back to an
	// older value silently: the operation becomes a technical failure.
	FailureReadFailed FailureCode = "read-failed"
	// FailureStale is a value older than twice the declared interval. The
	// design promised the value would be current within one interval; twice
	// that means the promise was not kept.
	FailureStale FailureCode = "stale"
	// FailureDuplicate is a setting declared twice in one sheet.
	FailureDuplicate FailureCode = "duplicate"
)

// Failure is one reason a value could not be served. It names the sheet and
// setting and never a value.
type Failure struct {
	Code    FailureCode
	Sheet   identity.CanonicalID
	Setting string
	Detail  string
}

// Error renders one failure. No value is included.
func (f Failure) Error() string {
	if f.Setting == "" {
		return fmt.Sprintf("%s: settings sheet %s: %s", f.Code, f.Sheet, f.Detail)
	}
	return fmt.Sprintf("%s: settings sheet %s, setting %s: %s", f.Code, f.Sheet, f.Setting, f.Detail)
}

// Refusal is the set of failures that stopped a read.
type Refusal struct {
	Failures []Failure
}

// Error renders every failure. No value is included.
func (r *Refusal) Error() string {
	parts := make([]string, 0, len(r.Failures))
	for _, failure := range r.Failures {
		parts = append(parts, failure.Error())
	}
	return "the operation cannot use these settings: " + strings.Join(parts, "; ")
}

// Value is one operation-owned value as read.
type Value struct {
	Name string
	Type identity.CanonicalID
	// Text is the value as the store holds it.
	Text string
	// IsInitial reports whether the value equals the design's initial value.
	// It is a convenience for a diagnostic, not a state: an operator may
	// deliberately restore the initial value.
	IsInitial bool
}

// Read is one sheet's values as read, with the time they were read.
type Read struct {
	Sheet    identity.CanonicalID
	Mode     ReadMode
	ReadAt   time.Time
	Interval time.Duration
	Values   []Value
}

// Result is everything one read produced.
type Result struct {
	Reads []Read
}

// Lookup returns one value by sheet and name, and whether it was read.
func (r Result) Lookup(sheet identity.CanonicalID, name string) (Value, bool) {
	for _, read := range r.Reads {
		if read.Sheet != sheet {
			continue
		}
		for _, value := range read.Values {
			if value.Name == name {
				return value, true
			}
		}
	}
	return Value{}, false
}

// ParseReadMode turns the design's `refresh=` word into a ReadMode and an
// interval. It accepts the same two words and the same interval spelling the
// parser accepts, and refuses anything else rather than guessing.
func ParseReadMode(refresh string) (ReadMode, time.Duration, error) {
	switch refresh {
	case string(ReadModeRestart):
		return ReadModeRestart, 0, nil
	case string(ReadModeImmediate):
		return ReadModeImmediate, 0, nil
	}
	interval, err := parseInterval(refresh)
	if err != nil {
		return "", 0, err
	}
	return ReadModeInterval, interval, nil
}

// parseInterval reads the one or more ASCII digits and the unit the design
// parser accepts. The runtime repeats the check rather than trusting the
// declaration, because a store adapter may be handed a Sheet built by a caller
// that did not come through that parser.
func parseInterval(text string) (time.Duration, error) {
	if len(text) < 2 {
		return 0, fmt.Errorf("refresh %q is not an interval", text)
	}
	unit := text[len(text)-1]
	var multiplier time.Duration
	switch unit {
	case 's':
		multiplier = time.Second
	case 'm':
		multiplier = time.Minute
	case 'h':
		multiplier = time.Hour
	default:
		return 0, fmt.Errorf("refresh %q has an unknown unit %q; write s, m or h", text, string(unit))
	}
	digits := text[:len(text)-1]
	value := time.Duration(0)
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, fmt.Errorf("refresh %q is not an interval", text)
		}
		value = value*10 + time.Duration(digits[i]-'0')
	}
	if value == 0 {
		return 0, fmt.Errorf("refresh %q is not a positive interval", text)
	}
	return value * multiplier, nil
}

// Options control one read.
type Options struct {
	// Now is the instant the caller considers current. A zero Now means
	// time.Now(); tests pass a fixed instant so a staleness boundary can be
	// pinned rather than slept through.
	Now func() time.Time
}

// ReadValues reads every sheet's current values from the store.
//
// It reads each declared setting, refuses a required setting the store holds no
// row for, and reports the instant the read happened. It does not decide
// staleness: that is Judge's job, because a caller may read once and serve for
// a while.
func ReadValues(sheets []Sheet, store Store, options Options) (Result, error) {
	if store == nil {
		return Result{}, fmt.Errorf("settings operation: no store supplied")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	var failures []Failure
	result := Result{}
	seenSheet := map[identity.CanonicalID]bool{}
	for _, sheet := range sheets {
		if seenSheet[sheet.Sheet] {
			failures = append(failures, Failure{
				Code: FailureDuplicate, Sheet: sheet.Sheet,
				Detail: "the same settings sheet is declared twice",
			})
			continue
		}
		seenSheet[sheet.Sheet] = true
		read := Read{Sheet: sheet.Sheet, Mode: sheet.Mode, Interval: sheet.Interval, ReadAt: now()}
		seenSetting := map[string]bool{}
		for _, setting := range sheet.Settings {
			if seenSetting[setting.Name] {
				failures = append(failures, Failure{
					Code: FailureDuplicate, Sheet: sheet.Sheet, Setting: setting.Name,
					Detail: "the same setting is declared twice",
				})
				continue
			}
			seenSetting[setting.Name] = true
			text, found, err := store.Lookup(sheet.Sheet, setting.Name)
			if err != nil {
				// The store's own error text may contain a value or a
				// connection string. Do not forward it: name the failure.
				failures = append(failures, Failure{
					Code: FailureReadFailed, Sheet: sheet.Sheet, Setting: setting.Name,
					Detail: "the store could not be read",
				})
				continue
			}
			if !found {
				if setting.Required {
					failures = append(failures, Failure{
						Code: FailureMissingRequired, Sheet: sheet.Sheet, Setting: setting.Name,
						Detail: "the store holds no value, and the setting is required",
					})
				}
				continue
			}
			read.Values = append(read.Values, Value{
				Name: setting.Name, Type: setting.Type, Text: text,
				IsInitial: setting.HasInitial && setting.Initial == text,
			})
		}
		result.Reads = append(result.Reads, read)
	}
	if len(failures) > 0 {
		return Result{}, &Refusal{Failures: failures}
	}
	return result, nil
}

// Judge reports whether a read value may be served at now.
//
// For ReadModeRestart the value was read at start-up and a restart is the only
// thing that changes it, so it is always fresh: no interval can expire.
//
// For ReadModeInterval the value is fresh until the declared interval elapses,
// and exhausted once twice the interval elapses. Exhausted is not the same as
// fresh=false: a value at 1.5 intervals is still serveable under the design's
// promise, but the caller should re-read; a value at 2.5 intervals must not be
// served, because the store has not answered for longer than the design
// allowed.
func Judge(read Read, now time.Time) StalenessReport {
	report := StalenessReport{Mode: read.Mode, ReadAt: read.ReadAt, Interval: read.Interval}
	report.Age = now.Sub(read.ReadAt)
	switch read.Mode {
	case ReadModeRestart, ReadModeImmediate:
		// ReadModeImmediate behaves like restart for a single read: the value
		// is read at the start of the operation and used for its duration.
		report.Fresh = true
		return report
	case ReadModeInterval:
		if read.Interval <= 0 {
			// The declaration said interval but stated no positive one. Do not
			// treat that as "no limit": refuse, because the design's promise is
			// unreadable.
			report.Fresh = false
			report.Exhausted = true
			return report
		}
		report.Fresh = report.Age <= read.Interval
		report.Exhausted = report.Age > 2*read.Interval
		return report
	default:
		report.Fresh = false
		report.Exhausted = true
		return report
	}
}

// JudgeAll judges every read in a result against now, and refuses when any read
// is exhausted.
//
// The refusal is one error for the whole result: a caller that received a
// partial answer could serve some sheets from an exhausted read.
func JudgeAll(result Result, now time.Time) (map[identity.CanonicalID]StalenessReport, error) {
	reports := map[identity.CanonicalID]StalenessReport{}
	var failures []Failure
	for _, read := range result.Reads {
		report := Judge(read, now)
		reports[read.Sheet] = report
		if report.Exhausted {
			failures = append(failures, Failure{
				Code: FailureStale, Sheet: read.Sheet,
				Detail: fmt.Sprintf("the value is %s old and the declared interval is %s", report.Age, report.Interval),
			})
		}
	}
	if len(failures) > 0 {
		return reports, &Refusal{Failures: failures}
	}
	return reports, nil
}

// SheetNames returns the sheet names in a stable order, for a diagnostic that
// must not vary between runs.
func SheetNames(sheets []Sheet) []identity.CanonicalID {
	names := make([]identity.CanonicalID, 0, len(sheets))
	for _, sheet := range sheets {
		names = append(names, sheet.Sheet)
	}
	sort.Slice(names, func(i, j int) bool { return names[i] < names[j] })
	return names
}
