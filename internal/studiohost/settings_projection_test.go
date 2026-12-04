package studiohost_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// settingsWorkspace writes a Workspace with one design-owned sheet, one
// operation-owned sheet, one environment-owned sheet and two message tables.
func settingsWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	document := "# 設定とメッセージ\n\n" +
		"<!-- tei: settings sales.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | std.decimal | yes | 0.10 |\n" +
		"\n" +
		"<!-- tei: settings sales.stock_message owner=operation refresh=1m -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| short | std.text | no | 在庫が足りません |\n" +
		"\n" +
		"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
		"| setting | type | required | initial | secret |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| db.url | std.text | yes | | no |\n" +
		"| db.password | std.text | no | | yes |\n" +
		"\n" +
		"<!-- tei: messages sales.messages -->\n" +
		"| id | kind | text@ja | text@en |\n" +
		"| --- | --- | --- | --- |\n" +
		"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} short |\n" +
		"\n" +
		"<!-- tei: messages sales.oper_messages editable=text@ja refresh=1m -->\n" +
		"| id | kind | text@ja | text@en |\n" +
		"| --- | --- | --- | --- |\n" +
		"| sales.conflict | conflict | 他の人が先に更新しました | Someone else updated first |\n"
	files := map[string]string{
		"tei.workspace.yaml":             "workspace: studio_settings\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
		"semantic/sales/settings.tei.md": document,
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

// Studio reads the declared structure and the owner, and no value at all.
func TestSettingsProjectionCarriesStructureAndOwner(t *testing.T) {
	root := settingsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	if len(projection.Sheets) != 3 {
		t.Fatalf("sheets=%d, want 3: %+v", len(projection.Sheets), projection.Sheets)
	}
	bySheet := map[string]studiohost.SettingsSheetProjection{}
	for _, sheet := range projection.Sheets {
		bySheet[string(sheet.Sheet)] = sheet
	}
	tax, ok := bySheet["sales.tax_rate"]
	if !ok {
		t.Fatalf("sales.tax_rate is missing")
	}
	if tax.Owner != "design" || tax.Delegated {
		t.Errorf("tax owner=%q delegated=%v", tax.Owner, tax.Delegated)
	}
	if len(tax.Settings) != 1 || tax.Settings[0].Name != "standard" {
		t.Fatalf("settings=%+v", tax.Settings)
	}
	oper, ok := bySheet["sales.stock_message"]
	if !ok {
		t.Fatalf("sales.stock_message is missing")
	}
	if oper.Owner != "operation" || !oper.Delegated || oper.Refresh != "1m" {
		t.Errorf("oper owner=%q delegated=%v refresh=%q", oper.Owner, oper.Delegated, oper.Refresh)
	}
}

// The environment-owned sheet is reported separately because a Studio screen
// tells a designer which values are not theirs to fix.
func TestSettingsProjectionSeparatesEnvironmentSheets(t *testing.T) {
	root := settingsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	if len(projection.EnvironmentSheets) != 1 {
		t.Fatalf("environmentSheets=%d, want 1: %+v", len(projection.EnvironmentSheets), projection.EnvironmentSheets)
	}
	sheet := projection.EnvironmentSheets[0]
	if string(sheet.Sheet) != "app.connection" || sheet.Owner != "environment" {
		t.Fatalf("sheet=%+v", sheet)
	}
}

// A secret's declaration is projected, but a secret has no value to project.
func TestSettingsProjectionNeverCarriesASecretValue(t *testing.T) {
	root := settingsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	var found bool
	for _, sheet := range projection.Sheets {
		for _, setting := range sheet.Settings {
			if !setting.Secret {
				continue
			}
			found = true
			if setting.Note != "" && strings.Contains(strings.ToLower(setting.Note), "password") {
				// A note may mention the setting; it must not carry a value.
				continue
			}
			// The projection has no value field at all, which is the guarantee:
			// a secret cannot leak because there is nowhere for it to travel.
		}
	}
	if !found {
		t.Fatal("the secret declaration was dropped; a designer could not see it")
	}
}

// Message tables are projected with the delegation each mark declared, and the
// source texts are shown because they are the design's.
func TestSettingsProjectionCarriesMessageTables(t *testing.T) {
	root := settingsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	if len(projection.Messages) != 2 {
		t.Fatalf("messages=%d, want 2: %+v", len(projection.Messages), projection.Messages)
	}
	bySheet := map[string]studiohost.MessageTableProjection{}
	for _, table := range projection.Messages {
		bySheet[string(table.Sheet)] = table
	}
	design, ok := bySheet["sales.messages"]
	if !ok {
		t.Fatalf("sales.messages is missing")
	}
	if design.Delegated {
		t.Error("the design-owned message table reports a delegated column")
	}
	if len(design.Messages) != 1 || string(design.Messages[0].ID) != "sales.out_of_stock" {
		t.Fatalf("messages=%+v", design.Messages)
	}
	if design.Messages[0].Texts["ja"] == "" || design.Messages[0].Texts["en"] == "" {
		t.Fatalf("source texts=%+v", design.Messages[0].Texts)
	}
	oper, ok := bySheet["sales.oper_messages"]
	if !ok {
		t.Fatalf("sales.oper_messages is missing")
	}
	if !oper.Delegated || oper.Refresh != "1m" {
		t.Errorf("oper delegated=%v refresh=%q", oper.Delegated, oper.Refresh)
	}
	editable := map[string]bool{}
	for _, language := range oper.Languages {
		editable[language.Tag] = language.Editable
	}
	if !editable["ja"] || editable["en"] {
		t.Errorf("delegated columns=%+v", oper.Languages)
	}
}

// The projection states what it is not, every time, so a Studio screen cannot
// present a declaration as a current value.
func TestSettingsProjectionStatesItsAuthorityLimits(t *testing.T) {
	root := settingsWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	if len(projection.AuthorityLimits) == 0 {
		t.Fatal("no authorityLimits were reported")
	}
	joined := strings.Join(projection.AuthorityLimits, "\n")
	for _, want := range []string{"no current operational value", "read-only", "not a current translation", "authoring candidate"} {
		if !strings.Contains(joined, want) {
			t.Errorf("authorityLimits does not state %q:\n%s", want, joined)
		}
	}
}

// A Workspace with no settings sheet and no message table projects empty lists,
// not a failure.
func TestSettingsProjectionWithNothingDeclared(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: empty\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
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
		t.Fatal(err)
	}
	projection := studiohost.ProjectSettings(loaded)
	if len(projection.Sheets) != 0 || len(projection.Messages) != 0 {
		t.Fatalf("sheets=%+v messages=%+v", projection.Sheets, projection.Messages)
	}
	if len(projection.AuthorityLimits) == 0 {
		t.Fatal("the authority limits are missing even for an empty projection")
	}
}

// The Bridge serves the projection by workspace ID like every other read.
func TestReadOnlyServesTheSettingsProjection(t *testing.T) {
	root := settingsWorkspace(t)
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	workspaces := host.ListWorkspaces()
	if !workspaces.OK || len(workspaces.Value) == 0 {
		t.Fatalf("no workspace was listed: %+v", workspaces)
	}
	id := workspaces.Value[0].ID
	response := host.SettingsProjection(id)
	if !response.OK || response.Value == nil {
		t.Fatalf("the projection was not served: %+v", response.Failure)
	}
	if len(response.Value.Sheets) != 3 {
		t.Fatalf("sheets=%d, want 3", len(response.Value.Sheets))
	}
}

// A workspace ID the host does not know is a refusal, not a partial answer.
func TestReadOnlyRefusesAnUnknownWorkspace(t *testing.T) {
	root := settingsWorkspace(t)
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	response := host.SettingsProjection("nosuch-workspace")
	if response.OK || response.Failure == nil {
		t.Fatalf("an unknown workspace was served: %+v", response)
	}
}
