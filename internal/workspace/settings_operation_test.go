package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/settingsop"
)

// operationSettingsDocument declares one sheet of each owner. Only the
// operation-owned one is the store's to provide.
const operationSettingsDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 |\n" +
	"\n" +
	"<!-- tei: settings sales.return_reason owner=operation refresh=5m -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| damaged | std.text | yes | 破損 |\n" +
	"| other | std.text | no | その他 |\n" +
	"\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | |\n"

func operationSettingsWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: operation_settings\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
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
	return root
}

// Only operation-owned sheets reach the store. A design-owned value travels
// with the application and cannot change without a rebuild, and an
// environment-owned value belongs to the deployment.
func TestOperationSheetsIncludeOnlyOperationOwned(t *testing.T) {
	loaded, err := Load(operationSettingsWorkspace(t, operationSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := loaded.OperationSheets()
	if err != nil {
		t.Fatalf("the operation sheets were refused: %v", err)
	}
	if len(sheets) != 1 {
		t.Fatalf("sheets=%d, want only the operation-owned one: %+v", len(sheets), sheets)
	}
	if string(sheets[0].Sheet) != "sales.return_reason" {
		t.Fatalf("sheet=%q, want sales.return_reason", sheets[0].Sheet)
	}
	// The declared cadence is resolved into the mode the runtime acts on.
	if sheets[0].Mode != settingsop.ReadModeInterval {
		t.Errorf("mode=%q", sheets[0].Mode)
	}
	if sheets[0].Interval != 5*time.Minute {
		t.Errorf("interval=%v, want 5m", sheets[0].Interval)
	}
	if sheets[0].DeclaredRefresh != "5m" {
		t.Errorf("declaredRefresh=%q", sheets[0].DeclaredRefresh)
	}
	if len(sheets[0].Settings) != 2 {
		t.Fatalf("settings=%+v", sheets[0].Settings)
	}
	// The design's initial value travels with the declaration so a caller can
	// report "still the initial value"; it is never served as the current one.
	if sheets[0].Settings[0].Initial != "破損" || !sheets[0].Settings[0].HasInitial {
		t.Fatalf("initial=%+v", sheets[0].Settings[0])
	}
	if !sheets[0].Settings[0].Required {
		t.Error("the required flag was lost")
	}
	if sheets[0].Settings[1].Required {
		t.Error("an optional setting is reported as required")
	}
}

// A deployment that supplies every required operation value resolves through
// the Workspace.
func TestResolveOperationOfACompleteStore(t *testing.T) {
	loaded, err := Load(operationSettingsWorkspace(t, operationSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	result, err := loaded.ResolveOperation(
		settingsop.MapStore{"sales.return_reason": {"damaged": "破損", "other": "その他"}},
		settingsop.Options{Now: func() time.Time { return at }})
	if err != nil {
		t.Fatalf("a complete store was refused: %v", err)
	}
	damaged, ok := result.Lookup("sales.return_reason", "damaged")
	if !ok || damaged.Text != "破損" {
		t.Fatalf("damaged=%+v ok=%v", damaged, ok)
	}
	// A design-owned setting is not resolved from the store at all.
	if _, ok := result.Lookup("sales.tax_rate", "standard"); ok {
		t.Fatal("a design-owned setting was resolved from the store")
	}
	// Nor is an environment-owned one.
	if _, ok := result.Lookup("app.connection", "db.url"); ok {
		t.Fatal("an environment-owned setting was resolved from the operation store")
	}
}

// A required operation value the store holds no row for refuses the read.
func TestResolveOperationRefusesMissingRequired(t *testing.T) {
	loaded, err := Load(operationSettingsWorkspace(t, operationSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	_, err = loaded.ResolveOperation(settingsop.MapStore{}, settingsop.Options{})
	if err == nil {
		t.Fatal("a store missing a required value was accepted")
	}
	if !contains(err.Error(), "damaged") {
		t.Fatalf("error=%q, want it to name the missing setting", err)
	}
}

// A Workspace with no operation-owned sheet has nothing to read, and that is
// not a refusal.
func TestResolveOperationWithNoOperationSheet(t *testing.T) {
	document := "# 設定\n\n" +
		"<!-- tei: settings sales.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | std.decimal | yes | 0.10 |\n"
	loaded, err := Load(operationSettingsWorkspace(t, document))
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := loaded.OperationSheets()
	if err != nil {
		t.Fatal(err)
	}
	if len(sheets) != 0 {
		t.Fatalf("sheets=%+v", sheets)
	}
	result, err := loaded.ResolveOperation(settingsop.MapStore{}, settingsop.Options{})
	if err != nil {
		t.Fatalf("a workspace with no operation sheet was refused: %v", err)
	}
	if len(result.Reads) != 0 {
		t.Fatalf("reads=%+v", result.Reads)
	}
}

// OperationSheetByName finds one sheet's declaration.
func TestOperationSheetByName(t *testing.T) {
	loaded, err := Load(operationSettingsWorkspace(t, operationSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	sheet, ok, err := loaded.OperationSheetByName("sales.return_reason")
	if err != nil || !ok {
		t.Fatalf("sheet not found: ok=%v err=%v", ok, err)
	}
	if string(sheet.Sheet) != "sales.return_reason" {
		t.Fatalf("sheet=%q", sheet.Sheet)
	}
	if _, ok, err := loaded.OperationSheetByName("sales.tax_rate"); err != nil || ok {
		t.Fatalf("a design-owned sheet was returned as an operation sheet: ok=%v err=%v", ok, err)
	}
}

// contains is a small helper so the test does not import strings for one call.
func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
