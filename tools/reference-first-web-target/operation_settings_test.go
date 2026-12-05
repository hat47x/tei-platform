//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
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
