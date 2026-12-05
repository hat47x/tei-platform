//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
	"fmt"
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
	if o == nil {
		return settingsop.Result{}, nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	if !o.loaded {
		return o.reRead(now)
	}
	// A loaded value is judged per sheet. A sheet whose mode is restart or
	// immediate never goes stale; an interval sheet is re-read when its cadence
	// says so, and an exhausted one is re-read rather than served.
	schedule := settingsop.DueAll(o.result)
	if schedule.Earliest.IsZero() || now.Before(schedule.Earliest) {
		if _, err := settingsop.JudgeAll(o.result, now); err != nil {
			return o.reRead(now)
		}
		return o.result, nil
	}
	return o.reRead(now)
}

// reRead reads every sheet again and replaces the cached result. The caller
// holds o.mu.
func (o *operationSettings) reRead(now time.Time) (settingsop.Result, error) {
	result, err := settingsop.ReadValues(o.sheets, o.store, settingsop.Options{Now: func() time.Time { return now }})
	if err != nil {
		return settingsop.Result{}, err
	}
	o.result, o.loaded = result, true
	return o.result, nil
}

// value returns one operation-owned text, or false when the sheet declares no
// such setting. A caller that branches on an operation value reads it here
// rather than opening the store a second time, which would break the
// one-point-in-time rule.
func (o *operationSettings) value(sheet, name string) (string, bool) {
	if o == nil {
		return "", false
	}
	if _, err := o.ValueForOperation(); err != nil {
		return "", false
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	value, ok := o.result.Lookup(core.CanonicalID(sheet), name)
	if !ok {
		return "", false
	}
	return value.Text, true
}
