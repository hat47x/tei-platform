package settingmaint

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/settingsop"
)

// memoryStore is an in-memory write-side store, so the flow tests can name a
// real save and a real read.
type memoryStore struct {
	values map[string]string
	saves  int
}

func (m *memoryStore) Save(sheet core.CanonicalID, name string, value string) error {
	m.saves++
	m.values[name] = value
	return nil
}

func (m *memoryStore) Current(sheet core.CanonicalID, name string) (string, bool, error) {
	value, ok := m.values[name]
	return value, ok, nil
}

// maintSheet is one operation-owned sheet with a required, an optional and a
// secret setting.
func maintSheet() settingsop.Sheet {
	return settingsop.Sheet{
		Sheet: "sales.stock_message",
		Mode:  settingsop.ReadModeInterval,
		Settings: []settingsop.Setting{
			{Name: "short", Type: "std.text", Initial: "在庫が足りません", HasInitial: true},
			{Name: "threshold", Type: "std.decimal", Required: true, Initial: "5", HasInitial: true},
			{Name: "api_key", Type: "std.text", Required: true, Secret: true},
		},
	}
}

// An accepted save reaches the store; a refused save never does.
func TestSaveOneStoresOnlyAnAcceptedSave(t *testing.T) {
	store := &memoryStore{values: map[string]string{}}
	result, err := SaveOne(maintSheet(), store, "short", "在庫がわずかしかありません")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Decision != DecisionAccept || store.saves != 1 {
		t.Fatalf("result=%+v saves=%d", result, store.saves)
	}
	// A refused save leaves the store untouched.
	result, err = SaveOne(maintSheet(), store, "nosuch", "任意の値")
	if err != nil {
		t.Fatalf("refused save returned an error: %v", err)
	}
	if result.Decision != DecisionRefuse || result.Refusal == nil {
		t.Fatalf("result=%+v", result)
	}
	if store.saves != 1 {
		t.Fatalf("saves=%d after a refusal, want 1 (the refusal must not write)", store.saves)
	}
}

// A secret save is refused and never stored, even by accident.
func TestSaveOneNeverStoresASecret(t *testing.T) {
	store := &memoryStore{values: map[string]string{}}
	result, err := SaveOne(maintSheet(), store, "api_key", "hunter2")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if result.Decision != DecisionRefuse {
		t.Fatal("a secret save was accepted")
	}
	if _, ok := store.values["api_key"]; ok {
		t.Fatal("the secret reached the store")
	}
}

// ScreenRows shows one row per declared setting, in declaration order, with
// the store's current value and the design's initial value side by side.
func TestScreenRowsShowsCurrentAlongsideTheInitial(t *testing.T) {
	store := &memoryStore{values: map[string]string{"short": "在庫がわずかしかありません"}}
	rows, errs := ScreenRows(maintSheet(), store)
	if len(errs) != 0 {
		t.Fatalf("errors=%v", errs)
	}
	if len(rows) != 3 {
		t.Fatalf("rows=%d, want 3", len(rows))
	}
	if rows[0].Name != "short" || rows[0].Current != "在庫がわずかしかありません" || !rows[0].Found {
		t.Fatalf("row[0]=%+v", rows[0])
	}
	if rows[0].Initial != "在庫が足りません" {
		t.Fatalf("initial=%q", rows[0].Initial)
	}
	// A successful read with no row is not an observation of an initial value.
	if rows[1].Name != "threshold" || rows[1].Found {
		t.Fatalf("row[1]=%+v, want not-found", rows[1])
	}
	// The declaration travels so the screen can mark it.
	if !rows[1].Required {
		t.Fatal("the required marker was lost")
	}
	if !rows[2].Secret {
		t.Fatal("the secret marker was lost in projection")
	}
}

// The screen's declaration must mark a secret, so the template can refuse to
// render an input for it.
func TestScreenRowsCarriesTheSecretMarker(t *testing.T) {
	sheet := maintSheet()
	for i := range sheet.Settings {
		if sheet.Settings[i].Name == "api_key" {
			sheet.Settings[i].Secret = true
		}
	}
	rows, errs := ScreenRows(sheet, &memoryStore{values: map[string]string{}})
	if len(errs) != 0 {
		t.Fatalf("errors=%v", errs)
	}
	if !rows[2].Secret {
		t.Fatal("the secret marker was lost in projection")
	}
}

// A secret supplied outside the maintenance form is not part of the view.
func TestScreenRowsNeverCarriesStoredSecret(t *testing.T) {
	sheet := maintSheet()
	sheet.Settings[2].Initial = "synthetic-initial-secret"
	sheet.Settings[2].HasInitial = true
	store := &memoryStore{values: map[string]string{"api_key": "synthetic-stored-secret", "short": ""}}
	rows, errs := ScreenRows(sheet, store)
	if len(errs) != 0 || len(rows) != 3 {
		t.Fatalf("rows=%d errors=%d", len(rows), len(errs))
	}
	if !rows[2].Secret || !rows[2].Found || rows[2].Current != "" || rows[2].Initial != "" || rows[2].HasInitial {
		t.Fatal("secret presence or non-disclosure contract failed")
	}
	if !rows[0].Found || rows[0].Current != "" {
		t.Fatal("a stored non-secret empty string lost its presence")
	}
}

// A read error for one row does not hide the others.
func TestScreenRowsReportsAReadErrorPerRow(t *testing.T) {
	store := StoreFunc{
		CurrentFunc: func(sheet core.CanonicalID, name string) (string, bool, error) {
			if name == "threshold" {
				return "", false, &storeReadError{message: "locked"}
			}
			return "", false, nil
		},
	}
	rows, errs := ScreenRows(maintSheet(), store)
	if len(errs) != 1 {
		t.Fatalf("errors=%d, want 1", len(errs))
	}
	// The other rows still answered.
	if rows[0].Found || rows[0].ReadFailed {
		t.Fatalf("row[0]=%+v, want a successful not-found read", rows[0])
	}
	if rows[1].Found || !rows[1].ReadFailed || rows[1].Current != "" {
		t.Fatal("failed read was not distinguished from a missing row")
	}
	if !strings.Contains(errs[0].Error(), "locked") {
		t.Fatalf("error=%q", errs[0])
	}
}

func TestScreenRowsWithoutStoreProjectsDeclarations(t *testing.T) {
	rows, errs := ScreenRows(maintSheet(), nil)
	if len(errs) != 0 || len(rows) != 3 {
		t.Fatalf("rows=%d errors=%d", len(rows), len(errs))
	}
	if rows[0].Name != "short" || rows[0].Initial != "在庫が足りません" || !rows[1].Required || !rows[2].Secret {
		t.Fatal("declarations were lost without a store")
	}
	for _, row := range rows {
		if row.Found || row.ReadFailed || row.Current != "" {
			t.Fatal("a store-less projection claimed a current read")
		}
	}
}

type storeReadError struct{ message string }

func (e *storeReadError) Error() string { return e.message }
