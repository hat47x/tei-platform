package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// settingsSheetDocument is the one settings document the tests below write.
// It carries one sheet of each owner so the Load exercises all three.
const settingsSheetDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial | note |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| standard | stock.rate | yes | 0.10 | the standard rate |\n" +
	"| reduced | stock.rate | yes | 0.08 | |\n" +
	"\n" +
	"<!-- tei: settings sales.message owner=operation refresh=1m -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| short | std.text | no | 在庫が足りません |\n" +
	"\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial | secret |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | | no |\n" +
	"| db.password | std.text | no | | yes |\n"

// settingsSheetWorkspace writes a Workspace whose Data declares the type the
// settings sheets name, plus the settings document.
func settingsSheetWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: settings_sheet\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
		// The type is declared in a native source the settings document does
		// not own: the sheet's types are resolved after every source is read.
		"semantic/stock/stock.tei": "namespace stock\n\ntype Rate from std.decimal\n",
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

// A settings table is read beside the World, and each of the three owners keeps
// the meaning the mark gave it.
func TestSettingsTablesAreReadBesideTheWorld(t *testing.T) {
	loaded, err := Load(settingsSheetWorkspace(t, settingsSheetDocument))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SettingsSheets) != 3 {
		t.Fatalf("sheets=%d, want 3: %+v", len(loaded.SettingsSheets), loaded.SettingsSheets)
	}
	bySheet := map[string]SettingsSheet{}
	for _, sheet := range loaded.SettingsSheets {
		bySheet[string(sheet.Sheet)] = sheet
	}
	tax, ok := bySheet["sales.tax_rate"]
	if !ok {
		t.Fatalf("sales.tax_rate is missing: %+v", loaded.SettingsSheets)
	}
	if tax.Owner != syntax.SettingOwnerDesign {
		t.Fatalf("tax rate owner=%q, want design", tax.Owner)
	}
	if tax.Refresh != "" {
		t.Fatalf("tax rate refresh=%q, want none", tax.Refresh)
	}
	if len(tax.Settings) != 2 {
		t.Fatalf("tax rate settings=%d, want 2", len(tax.Settings))
	}
	if string(tax.Settings[0].Type.ID) != "stock.rate" || !tax.Settings[0].Required || tax.Settings[0].Initial != "0.10" {
		t.Fatalf("the resolved setting is wrong: %+v", tax.Settings[0])
	}

	message, ok := bySheet["sales.message"]
	if !ok {
		t.Fatalf("sales.message is missing")
	}
	if message.Owner != syntax.SettingOwnerOperation || message.Refresh != "1m" {
		t.Fatalf("message sheet owner=%q refresh=%q", message.Owner, message.Refresh)
	}

	connection, ok := bySheet["app.connection"]
	if !ok {
		t.Fatalf("app.connection is missing")
	}
	if connection.Owner != syntax.SettingOwnerEnvironment || connection.Refresh != syntax.SettingRefreshRestart {
		t.Fatalf("connection sheet owner=%q refresh=%q", connection.Owner, connection.Refresh)
	}
	// A required environment value states no initial value; a secret does not
	// state its value at all. Both stay apart from "the column was absent".
	if connection.Settings[0].HasInitial {
		t.Fatal("a required environment setting reported an initial value")
	}
	if connection.Settings[1].HasInitial {
		t.Fatal("a secret setting reported an initial value")
	}
	if !connection.Settings[1].Secret {
		t.Fatal("the secret flag was lost")
	}
}

// A sheet is not part of the World. Changing only which owner holds a sheet's
// values leaves the World fingerprint as it was, so the two decisions can be
// reviewed apart.
func TestSettingsOwnerChangeDoesNotMoveTheWorldFingerprint(t *testing.T) {
	design := settingsSheetWorkspace(t, settingsSheetDocument)
	operation := settingsSheetWorkspace(t, strings.Replace(settingsSheetDocument,
		"<!-- tei: settings sales.tax_rate -->",
		"<!-- tei: settings sales.tax_rate owner=operation refresh=5m -->", 1))

	first, err := Load(design)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Load(operation)
	if err != nil {
		t.Fatal(err)
	}
	if first.World.Semantics == nil || second.World.Semantics == nil {
		t.Fatalf("the Worlds were not loaded")
	}
	// The two Workspaces declare the same World because a settings sheet is not
	// a World definition. Compare the semantic namespaces, which is where a
	// settings sheet would land if it were one.
	if len(first.World.Semantics) != len(second.World.Semantics) {
		t.Fatalf("semantic namespaces=%d and %d", len(first.World.Semantics), len(second.World.Semantics))
	}
	for i := range first.World.Semantics {
		if len(first.World.Semantics[i].Data) != len(second.World.Semantics[i].Data) ||
			len(first.World.Semantics[i].Types) != len(second.World.Semantics[i].Types) {
			t.Fatalf("the owner change moved the semantic model: %+v vs %+v",
				first.World.Semantics[i], second.World.Semantics[i])
		}
	}
	if len(first.SettingsSheets) != len(second.SettingsSheets) {
		t.Fatalf("sheets=%d and %d", len(first.SettingsSheets), len(second.SettingsSheets))
	}
	if first.SettingsSheets[0].Owner == second.SettingsSheets[0].Owner {
		t.Fatalf("both loads report owner=%q; the change was not read", first.SettingsSheets[0].Owner)
	}
}

// A sheet that names a type no source declares stops the Load at the type cell,
// rather than being kept with an unresolved type.
func TestSettingsSheetRefusesUndeclaredType(t *testing.T) {
	broken := strings.Replace(settingsSheetDocument, "| standard | stock.rate | yes | 0.10 |", "| standard | stock.nosuchtype | yes | 0.10 |", 1)
	_, err := Load(settingsSheetWorkspace(t, broken))
	if err == nil {
		t.Fatal("a sheet naming an undeclared type was loaded")
	}
	if !strings.Contains(err.Error(), "no source declares that type") {
		t.Fatalf("error=%q, want it to name the missing type", err)
	}
}

// Two sources that declare the same sheet one identity with two declarations.
func TestSettingsSheetRefusesDuplicateSheet(t *testing.T) {
	root := settingsSheetWorkspace(t, settingsSheetDocument)
	second := "# 同じ設定\n\n" +
		"<!-- tei: settings sales.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | stock.rate | yes | 0.20 |\n"
	path := filepath.Join(root, "semantic", "sales", "settings-two.tei.md")
	if err := os.WriteFile(path, []byte(second), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root)
	if err == nil {
		t.Fatal("two declarations of one settings sheet were loaded")
	}
	if !strings.Contains(err.Error(), "one identity cannot have two declarations") {
		t.Fatalf("error=%q", err)
	}
}

// The pending list is emptied by a successful Load: it is a Load-time staging
// area, not a second result.
func TestSettingsSheetPendingListIsEmptied(t *testing.T) {
	loaded, err := Load(settingsSheetWorkspace(t, settingsSheetDocument))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.pendingSettingsSheets) != 0 {
		t.Fatalf("pending=%d, want none after Load", len(loaded.pendingSettingsSheets))
	}
}
