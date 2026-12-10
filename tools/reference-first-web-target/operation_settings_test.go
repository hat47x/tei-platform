package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/settingsop"
	"tei/internal/settingstartup"
)

// operationSheet is one operation-owned sheet in the leaf shape the reader
// takes. It is built here rather than read from a Workspace, because the
// reader must not depend on the Workspace loader: a frozen-World build excludes
// it (#6871).
func operationSheet(name string, mode settingsop.ReadMode, interval time.Duration, settings ...settingsop.Setting) settingsop.Sheet {
	return settingsop.Sheet{
		Sheet:           core.CanonicalID(name),
		Mode:            mode,
		Interval:        interval,
		DeclaredRefresh: interval.String(),
		Settings:        settings,
	}
}

// A reader with no operation-owned sheet is nil, so "no operation settings" is
// distinguishable from "not yet read".
func TestNewOperationSettingsIsNilWithoutSheets(t *testing.T) {
	operation, err := newOperationSettings(nil, nil)
	if err != nil {
		t.Fatalf("an empty declaration was refused: %v", err)
	}
	if operation != nil {
		t.Fatal("a reader was built for no operation sheet")
	}
	// A nil reader answers without error: there is nothing to read.
	if _, err := operation.ValueForOperation(); err != nil {
		t.Fatalf("a nil reader returned an error: %v", err)
	}
}

// A design that declares operation-owned sheets but supplies no store is
// refused. The Target has no store of its own; a deployment that wants
// operation-owned values supplies one. Refusing is better than serving an
// application whose values are permanently absent.
func TestNewOperationSettingsRefusesAMissingStore(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
	}
	_, err := newOperationSettings(sheets, nil)
	if err == nil {
		t.Fatal("a missing store was accepted")
	}
	if !strings.Contains(err.Error(), "no store was supplied") {
		t.Fatalf("error=%q", err)
	}
}

// One operation reads the store once and uses the same value for its whole
// duration.
func TestValueForOperationReadsOnceWithinACadence(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true},
			settingsop.Setting{Name: "other", Type: "std.text"},
		),
	}
	store := &countingStore{values: map[string]string{"damaged": "破損", "other": "その他"}}
	operation, err := newOperationSettings(sheets, store)
	if err != nil {
		t.Fatal(err)
	}
	first, err := operation.ValueForOperation()
	if err != nil {
		t.Fatalf("the first read failed: %v", err)
	}
	if store.reads != 2 {
		t.Fatalf("reads=%d, want 2 (one per declared setting)", store.reads)
	}
	// A second operation inside the cadence serves the same value without
	// touching the store again.
	second, err := operation.ValueForOperation()
	if err != nil {
		t.Fatalf("the second read failed: %v", err)
	}
	if store.reads != 2 {
		t.Fatalf("reads=%d after a second operation, want 2", store.reads)
	}
	a, _ := first.Lookup("sales.return_reason", "damaged")
	b, _ := second.Lookup("sales.return_reason", "damaged")
	if a.Text != b.Text || a.Text != "破損" {
		t.Fatalf("first=%+v second=%+v", a, b)
	}
}

// The declared value is returned by name.
func TestValueForOperationReturnsTheDeclaredValue(t *testing.T) {
	sheets := []settingsop.Sheet{
		operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
			settingsop.Setting{Name: "damaged", Type: "std.text", Required: true},
			settingsop.Setting{Name: "other", Type: "std.text"},
		),
	}
	store := settingsop.MapStore{"sales.return_reason": {"damaged": "破損", "other": "その他"}}
	operation, err := newOperationSettings(sheets, store)
	if err != nil {
		t.Fatal(err)
	}
	value, ok := operation.value("sales.return_reason", "other")
	if !ok || value != "その他" {
		t.Fatalf("value=%q ok=%v", value, ok)
	}
	// A setting the sheet does not declare is not found.
	if _, ok := operation.value("sales.return_reason", "nosuch"); ok {
		t.Fatal("an undeclared setting was found")
	}
}

// The reader takes the leaf declaration type, so a frozen-World build that
// excludes the Workspace loader can still carry it.
func TestOperationReaderNeedsNoWorkspaceLoader(t *testing.T) {
	// The declaration the reader takes is exactly what the startup input
	// carries, so a caller never has to reach back into the loader.
	input := settingstartup.Input{
		Loaded:          true,
		OperationSheets: 1,
		OperationDeclarations: []settingsop.Sheet{
			operationSheet("sales.return_reason", settingsop.ReadModeInterval, time.Hour,
				settingsop.Setting{Name: "damaged", Type: "std.text", Required: true}),
		},
	}
	operation, err := newOperationSettings(input.OperationDeclarations,
		settingsop.MapStore{"sales.return_reason": {"damaged": "破損"}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := operation.ValueForOperation()
	if err != nil {
		t.Fatal(err)
	}
	value, ok := result.Lookup("sales.return_reason", "damaged")
	if !ok || value.Text != "破損" {
		t.Fatalf("value=%+v ok=%v", value, ok)
	}
}

// Each sheet has its own cadence. Later operations must not change the
// values an earlier operation already adopted.
func TestOperationSettingsUsesEachSheetsCadence(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	item := settingsop.Setting{Name: "value", Type: "std.text", Required: true}
	sheets := []settingsop.Sheet{
		operationSheet("sales.restart", settingsop.ReadModeRestart, 0, item),
		operationSheet("sales.immediate", settingsop.ReadModeImmediate, 0, item),
		operationSheet("sales.fast", settingsop.ReadModeInterval, time.Minute, item),
		operationSheet("sales.slow", settingsop.ReadModeInterval, time.Hour, item),
	}
	values := map[core.CanonicalID]string{"sales.restart": "old", "sales.immediate": "old", "sales.fast": "old", "sales.slow": "old"}
	calls := map[core.CanonicalID]int{}
	store := settingsop.StoreFunc(func(sheet core.CanonicalID, _ string) (string, bool, error) {
		calls[sheet]++
		return values[sheet], true, nil
	})
	o, err := newOperationSettings(sheets, store)
	if err != nil {
		t.Fatal(err)
	}
	first, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	for id := range values {
		values[id] = "new"
	}
	now = now.Add(time.Minute)
	second, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id    core.CanonicalID
		want  string
		calls int
	}{
		{"sales.restart", "old", 1},
		{"sales.immediate", "new", 2},
		{"sales.fast", "new", 2},
		{"sales.slow", "old", 1},
	} {
		old, okOld := first.Lookup(tc.id, "value")
		got, ok := second.Lookup(tc.id, "value")
		if !okOld || old.Text != "old" || !ok || got.Text != tc.want || calls[tc.id] != tc.calls {
			t.Fatalf("sheet %s: first=%+v second=%+v reads=%d", tc.id, old, got, calls[tc.id])
		}
	}
	// A caller's returned slice must not modify the cached restart read.
	second.Reads[0].Values[0].Text = "caller mutation"
	third, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := third.Lookup("sales.restart", "value"); !ok || got.Text != "old" {
		t.Fatal("caller changed the cached restart value")
	}
}

// A read error may retain the preceding interval value through twice the
// interval, but must not reset its age or hide missing required settings.
func TestOperationSettingsIntervalFailureKeepsOriginalAge(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time { return now }
	sheet := operationSheet("sales.interval", settingsop.ReadModeInterval, time.Minute,
		settingsop.Setting{Name: "value", Type: "std.text", Required: true})
	fail, found := false, true
	text := "old"
	store := settingsop.StoreFunc(func(_ core.CanonicalID, _ string) (string, bool, error) {
		if fail {
			return "", false, errors.New("synthetic unavailable store")
		}
		return text, found, nil
	})
	o, err := newOperationSettings([]settingsop.Sheet{sheet}, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.valueForOperation(clock); err != nil {
		t.Fatal(err)
	}
	fail = true
	for _, age := range []time.Duration{90 * time.Second, 2 * time.Minute} {
		now = start.Add(age)
		got, err := o.valueForOperation(clock)
		if err != nil || len(got.Reads) != 1 || !got.Reads[0].ReadAt.Equal(start) {
			t.Fatalf("age %s: original read not retained: %v", age, err)
		}
		if value, ok := got.Lookup(sheet.Sheet, "value"); !ok || value.Text != "old" {
			t.Fatal("fallback did not retain the original value")
		}
	}
	now = start.Add(2*time.Minute + time.Nanosecond)
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("exhausted interval was served")
	}
	fail, text = false, "new"
	got, err := o.valueForOperation(clock)
	if err != nil || len(got.Reads) != 1 || !got.Reads[0].ReadAt.Equal(now) {
		t.Fatalf("recovery did not adopt the fresh read: %v", err)
	}
	if value, ok := got.Lookup(sheet.Sheet, "value"); !ok || value.Text != "new" {
		t.Fatal("recovery did not adopt the new value")
	}
	found = false
	now = now.Add(time.Minute)
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("a known missing required value was hidden by fallback")
	}
}

func TestOperationSettingsImmediateNeverFallsBack(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	sheet := operationSheet("sales.immediate", settingsop.ReadModeImmediate, 0,
		settingsop.Setting{Name: "value", Type: "std.text", Required: true})
	fail := false
	store := settingsop.StoreFunc(func(_ core.CanonicalID, _ string) (string, bool, error) {
		if fail {
			return "", false, errors.New("synthetic unavailable store")
		}
		return "old", true, nil
	})
	o, err := newOperationSettings([]settingsop.Sheet{sheet}, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.valueForOperation(clock); err != nil {
		t.Fatal(err)
	}
	fail = true
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("immediate read fell back to an old value")
	}
}

// A failed operation must not roll a successful independent sheet read
// back to an older value, nor expose a partial operation result.
func TestOperationSettingsRetainsObservationAcrossOtherSheetFailure(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time { return now }
	item := settingsop.Setting{Name: "value", Type: "std.text", Required: true}
	interval := operationSheet("sales.interval", settingsop.ReadModeInterval, time.Minute, item)
	immediate := operationSheet("sales.immediate", settingsop.ReadModeImmediate, 0, item)
	text := "old"
	failInterval, failImmediate := false, false
	store := settingsop.StoreFunc(func(sheet core.CanonicalID, _ string) (string, bool, error) {
		if sheet == interval.Sheet {
			if failInterval {
				return "", false, errors.New("synthetic interval failure")
			}
			return text, true, nil
		}
		if failImmediate {
			return "", false, errors.New("synthetic immediate failure")
		}
		return "available", true, nil
	})
	o, err := newOperationSettings([]settingsop.Sheet{interval, immediate}, store)
	if err != nil {
		t.Fatal(err)
	}
	first, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	now = start.Add(time.Minute)
	text, failImmediate = "new", true
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("failed operation exposed a partial result")
	}
	now = start.Add(2 * time.Minute)
	failInterval, failImmediate = true, false
	got, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	value, ok := got.Lookup(interval.Sheet, "value")
	if !ok || value.Text != "new" || !got.Reads[0].ReadAt.Equal(start.Add(time.Minute)) {
		t.Fatal("later fallback did not retain the latest successful observation")
	}
	if previous, ok := first.Lookup(interval.Sheet, "value"); !ok || previous.Text != "old" {
		t.Fatal("an earlier operation's values were changed")
	}
}

// After the store has confirmed a required row is absent, a transient error
// cannot revive its previously cached value.
func TestOperationSettingsDoesNotReviveKnownMissingRequiredValue(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	now := start
	clock := func() time.Time { return now }
	sheet := operationSheet("sales.interval", settingsop.ReadModeInterval, time.Minute,
		settingsop.Setting{Name: "value", Type: "std.text", Required: true})
	found, fail := true, false
	value := "old"
	store := settingsop.StoreFunc(func(_ core.CanonicalID, _ string) (string, bool, error) {
		if fail {
			return "", false, errors.New("synthetic unavailable store")
		}
		return value, found, nil
	})
	o, err := newOperationSettings([]settingsop.Sheet{sheet}, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := o.valueForOperation(clock); err != nil {
		t.Fatal(err)
	}
	now = start.Add(time.Minute)
	found = false
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("missing required row was accepted")
	}
	fail = true
	now = start.Add(90 * time.Second)
	if got, err := o.valueForOperation(clock); err == nil || len(got.Reads) != 0 {
		t.Fatal("a read error revived a known missing value")
	}
	fail, found, value = false, true, "restored"
	got, err := o.valueForOperation(clock)
	if err != nil {
		t.Fatal(err)
	}
	if current, ok := got.Lookup(sheet.Sheet, "value"); !ok || current.Text != "restored" {
		t.Fatal("successful recovery did not restore the observation")
	}
}

// countingStore counts how many Lookups it served.
type countingStore struct {
	values map[string]string
	reads  int
}

func (s *countingStore) Lookup(sheet core.CanonicalID, name string) (string, bool, error) {
	s.reads++
	value, ok := s.values[name]
	return value, ok, nil
}
