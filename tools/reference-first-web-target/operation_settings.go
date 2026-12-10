package main

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"tei/internal/core"
	"tei/internal/settingsop"
)

// operationSettings holds the reference Target's operation-owned settings and
// serves them under the design's declared read cadence.
//
// The design splits a settings sheet three ways. This file is the middle one:
// an operation-owned value lives in the application's store, an operator
// changes it while the application serves, and the design states when a change
// is read (`refresh=`).
//
// The rule the runtime must keep is one sentence: **an operation uses one
// point-in-time value for its whole duration.** Re-reading in the middle of an
// operation would let two rows of one response be computed with two different
// values, which is a business answer no single read supports.
//
// So the shape is: read once, judge the age at the start of an operation, and
// re-read only when the design says a re-read is due. Between two operations a
// re-read is safe; inside one it is not.
//
// What this file does not do:
//
//   - It does not run a ticker. A timer belongs to the Host that owns the
//     process lifetime; internal/settingsop answers when a read is due and
//     lets the caller decide.
//   - It does not write. The generated maintenance screen owns the write path.
//   - It does not check a value's declared type. That belongs to the type
//     reader.
//   - It does not import the Workspace loader. The sheets arrive as the leaf
//     type internal/settingsop declares, so a frozen-World build that excludes
//     the loader can still carry this reader (#6871).
type operationSettings struct {
	sheets []settingsop.Sheet
	store  settingsop.Store

	mu     sync.Mutex
	result settingsop.Result
	loaded bool
}

// newOperationSettings builds the reader for the operation-owned sheets.
//
// It returns nil when there are no operation-owned sheets: the Target then has
// nothing to read from a store, and carrying an empty reader would make "no
// operation settings" indistinguishable from "not yet read".
//
// A design that declares operation-owned sheets but supplies no store is
// refused. The Target has no store of its own; a deployment that wants
// operation-owned values supplies one here. Refusing is better than serving an
// application whose values are permanently absent.
func newOperationSettings(sheets []settingsop.Sheet, store settingsop.Store) (*operationSettings, error) {
	if len(sheets) == 0 {
		return nil, nil
	}
	if store == nil {
		return nil, fmt.Errorf(
			"this application declares %d operation-owned settings sheet(s), but no store was supplied",
			len(sheets))
	}
	return &operationSettings{sheets: sheets, store: store}, nil
}

// ValueForOperation reads the operation-owned values for one operation.
//
// It returns the values the caller must use for this operation's whole
// duration. Re-reading happens only when the design's cadence says it is due;
// an exhausted value is a technical failure, not a stale answer.
func (o *operationSettings) ValueForOperation() (settingsop.Result, error) {
	return o.valueForOperation(time.Now)
}

// The clock is read under the same lock as the cache. Tests can supply a
// fixed clock without sleeping or changing the production time source.
func (o *operationSettings) valueForOperation(clock func() time.Time) (settingsop.Result, error) {
	if o == nil {
		return settingsop.Result{}, nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := clock()
	options := settingsop.Options{Now: func() time.Time { return now }}
	var next settingsop.Result
	if !o.loaded {
		// The full first read also checks duplicate declarations.
		var err error
		next, err = settingsop.ReadValues(o.sheets, o.store, options)
		if err != nil {
			return settingsop.Result{}, err
		}
	} else {
		// Preserve declaration order and build a new result. Never change
		// a previous operation's adopted values in place.
		next.Reads = make([]settingsop.Read, 0, len(o.sheets))
		for i, sheet := range o.sheets {
			previous := o.result.Reads[i]
			due := settingsop.DueFor(previous, previous.ReadAt)
			if sheet.Mode != settingsop.ReadModeImmediate &&
				(!due.ReReads || now.Before(due.At)) {
				next.Reads = append(next.Reads, previous)
				continue
			}
			fresh, err := settingsop.ReadValues([]settingsop.Sheet{sheet}, o.store, options)
			if err != nil {
				// A temporary store failure allows an interval read to keep
				// its previous value only within the existing age bound.
				// Missing required values and invalid declarations are not
				// temporary read failures. Immediate reads never fall back.
				if sheet.Mode != settingsop.ReadModeInterval ||
					settingsop.Judge(previous, now).Exhausted || !onlySettingReadFailures(err) {
					return settingsop.Result{}, err
				}
				log.Print("TEI operation settings: refresh failed; using previous interval read")
				next.Reads = append(next.Reads, previous)
				continue
			}
			next.Reads = append(next.Reads, fresh.Reads[0])
		}
	}
	if _, err := settingsop.JudgeAll(next, now); err != nil {
		return settingsop.Result{}, err
	}
	o.result, o.loaded = next, true
	// The caller owns its adopted values, not the mutable cache slices.
	result := settingsop.Result{Reads: append([]settingsop.Read(nil), next.Reads...)}
	for i := range result.Reads {
		result.Reads[i].Values = append([]settingsop.Value(nil), result.Reads[i].Values...)
	}
	return result, nil
}

func onlySettingReadFailures(err error) bool {
	var refusal *settingsop.Refusal
	if !errors.As(err, &refusal) || len(refusal.Failures) == 0 {
		return false
	}
	for _, failure := range refusal.Failures {
		if failure.Code != settingsop.FailureReadFailed {
			return false
		}
	}
	return true
}

// value is a single-value convenience read. A multi-value operation must
// call ValueForOperation once and use that result throughout the operation.
func (o *operationSettings) value(sheet, name string) (string, bool) {
	if o == nil {
		return "", false
	}
	result, err := o.ValueForOperation()
	if err != nil {
		return "", false
	}
	value, ok := result.Lookup(core.CanonicalID(sheet), name)
	if !ok {
		return "", false
	}
	return value.Text, true
}
