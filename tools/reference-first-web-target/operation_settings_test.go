//go:build ((tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)) && !tei_api_only

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/settingsop"
	"tei/internal/workspace"
)

// operationSettingsWorkspace writes a Workspace with one operation-owned sheet
// and returns the Load result.
func operationSettingsWorkspace(t *testing.T, document string) workspace.Result {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: target_operation_settings\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	if document != "" {
		files["semantic/sales/settings.tei.md"] = document
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the Workspace did not load: %v", err)
	}
	return loaded
}

const operationSheetDocument = "# 設定\n\n" +
	"<!-- tei: settings sales.return_reason owner=operation refresh=1h -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| damaged | std.text | yes | 破損 |\n" +
	"| other | std.text | no | その他 |\n"

// A Workspace with no operation-owned sheet produces a nil reader, so "no
// operation settings" is distinguishable from "not yet read".
func TestNewOperationSettingsIsNilWithoutSheets(t *testing.T) {
	operation, err := newOperationSettings(operationSettingsWorkspace(t, ""), nil)
	if err != nil {
		t.Fatalf("an empty Workspace was refused: %v", err)
	}
	if operation != nil {
		t.Fatal("a reader was built for a Workspace with no operation sheet")
	}
	// A nil reader answers without error: there is nothing to read.
	if _, err := operation.ValueForOperation(); err != nil {
		t.Fatalf("a nil reader returned an error: %v", err)
	}
}

// A Workspace that declares an operation-owned sheet and has no store is a
// refusal: the application would compute with no value at all.
func TestNewOperationSettingsRefusesAMissingStore(t *testing.T) {
	_, err := newOperationSettings(operationSettingsWorkspace(t, operationSheetDocument), nil)
	if err == nil {
		t.Fatal("a missing store was accepted")
	}
	if !containsText(err.Error(), "no store was supplied") {
		t.Fatalf("error=%q", err)
	}
}

// One operation reads the store once and uses the same value for its whole
// duration.
func TestValueForOperationReadsOnceWithinACadence(t *testing.T) {
	loaded := operationSettingsWorkspace(t, operationSheetDocument)
	store := &countingStore{values: map[string]string{"damaged": "破損", "other": "その他"}}
	operation, err := newOperationSettings(loaded, store)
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
	loaded := operationSettingsWorkspace(t, operationSheetDocument)
	store := settingsop.MapStore{"sales.return_reason": {"damaged": "破損", "other": "その他"}}
	operation, err := newOperationSettings(loaded, store)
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

// An exhausted value is re-read rather than served, and the re-read result is
// what the operation uses.
func TestValueForOperationReReadsAnExhaustedValue(t *testing.T) {
	loaded := operationSettingsWorkspace(t, operationSheetDocument)
	store := &countingStore{values: map[string]string{"damaged": "first"}}
	operation, err := newOperationSettings(loaded, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operation.ValueForOperation(); err != nil {
		t.Fatal(err)
	}
	before := store.reads
	// Force the cached read to look exhausted by moving its timestamp far back.
	operation.mu.Lock()
	operation.result.Reads[0].Interval = time.Nanosecond
	operation.readAt = time.Now().Add(-time.Hour)
	operation.result.Reads[0].ReadAt = operation.readAt
	operation.mu.Unlock()
	store.values["damaged"] = "second"
	result, err := operation.ValueForOperation()
	if err != nil {
		t.Fatalf("the re-read failed: %v", err)
	}
	if store.reads == before {
		t.Fatal("an exhausted value was served without a re-read")
	}
	value, _ := result.Lookup("sales.return_reason", "damaged")
	if value.Text != "second" {
		t.Fatalf("value=%q, want the re-read value", value.Text)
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

// containsText is a helper so the test does not import strings for one call.
func containsText(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
