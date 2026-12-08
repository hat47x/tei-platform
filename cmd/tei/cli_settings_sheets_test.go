package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// settingsSheetsResponse is the envelope the CLI emits for settings-sheets.
type settingsSheetsResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Result        *struct {
		Sheets []struct {
			Sheet     string `json:"sheet"`
			Owner     string `json:"owner"`
			Refresh   string `json:"refresh"`
			Delegated bool   `json:"delegated"`
			File      string `json:"file"`
			Settings  []struct {
				Name     string `json:"name"`
				Type     string `json:"type"`
				Required bool   `json:"required"`
				Secret   bool   `json:"secret"`
				Initial  string `json:"initial"`
				Note     string `json:"note"`
			} `json:"settings"`
		} `json:"sheets"`
		Workspace *struct {
			Name string `json:"name"`
		} `json:"workspace"`
		AuthorityLimits []string `json:"authorityLimits"`
	} `json:"result"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// settingsWorkspaceWithSheets writes a Workspace whose settings document is the
// argument. The CLI tests deliberately do not use reference/workspace: that
// Workspace's Model Revision is pinned by historical fixtures, so adding a
// document there would move their baselines for a reason unrelated to them.
func settingsWorkspaceWithSheets(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: settings_cli\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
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

const settingsCLIDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial | note |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 | 標準税率 |\n" +
	"\n" +
	"<!-- tei: settings sales.stock_message owner=operation refresh=1m -->\n" +
	"| setting | type | required | initial | note |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| short | std.text | no | 在庫が足りません | 運用担当が直せる |\n" +
	"\n" +
	"<!-- tei: settings order_entry.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial | secret |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| config.url | std.text | yes | | no |\n" +
	"| config.password | std.text | no | | yes |\n"

func runSettingsSheets(t *testing.T, workspace string) (int, settingsSheetsResponse) {
	t.Helper()
	var out bytes.Buffer
	code, err := settingsSheetsJSON(&out, workspace, "", 0)
	if err != nil {
		t.Fatalf("settingsSheetsJSON returned an error: %v", err)
	}
	var decoded settingsSheetsResponse
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("settings-sheets did not emit JSON: %v\n%s", err, out.String())
	}
	return code, decoded
}

// The three owners are projected with the delegation each mark declared, and a
// design-owned sheet reports no refresh.
func TestSettingsSheetsProjectsTheThreeOwners(t *testing.T) {
	code, response := runSettingsSheets(t, settingsWorkspaceWithSheets(t, settingsCLIDocument))
	if code != 0 {
		t.Fatalf("exit=%d, want 0: %+v", code, response.Error)
	}
	if !response.OK || response.Result == nil {
		t.Fatalf("response=%+v", response)
	}
	if response.SchemaVersion != "tei.cli.settings-sheets/v0" {
		t.Fatalf("schemaVersion=%q", response.SchemaVersion)
	}
	bySheet := map[string]struct {
		owner     string
		refresh   string
		delegated bool
	}{}
	for _, sheet := range response.Result.Sheets {
		bySheet[sheet.Sheet] = struct {
			owner     string
			refresh   string
			delegated bool
		}{sheet.Owner, sheet.Refresh, sheet.Delegated}
	}
	cases := []struct {
		sheet     string
		owner     string
		refresh   string
		delegated bool
	}{
		{"sales.tax_rate", "design", "", false},
		{"sales.stock_message", "operation", "1m", true},
		{"order_entry.connection", "environment", "restart", true},
	}
	for _, tc := range cases {
		got, ok := bySheet[tc.sheet]
		if !ok {
			t.Errorf("sheet %s is missing: %+v", tc.sheet, response.Result.Sheets)
			continue
		}
		if got.owner != tc.owner {
			t.Errorf("%s owner=%q, want %q", tc.sheet, got.owner, tc.owner)
		}
		if got.refresh != tc.refresh {
			t.Errorf("%s refresh=%q, want %q", tc.sheet, got.refresh, tc.refresh)
		}
		if got.delegated != tc.delegated {
			t.Errorf("%s delegated=%v, want %v", tc.sheet, got.delegated, tc.delegated)
		}
	}
}

// A secret is reported as a declaration and never as a value: the projection has
// no current value to leak, and the parser refuses a stated secret value.
func TestSettingsSheetsNeverReportsASecretValue(t *testing.T) {
	_, response := runSettingsSheets(t, settingsWorkspaceWithSheets(t, settingsCLIDocument))
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	var found bool
	for _, sheet := range response.Result.Sheets {
		for _, setting := range sheet.Settings {
			if !setting.Secret {
				continue
			}
			found = true
			if setting.Initial != "" {
				t.Errorf("secret %s.%s reported an initial value %q", sheet.Sheet, setting.Name, setting.Initial)
			}
		}
	}
	// The secret *declaration* is still projected, so a reader can see that the
	// value is a secret without seeing the value.
	if !found {
		t.Fatal("no secret setting was projected; the declaration was dropped")
	}
}

// An absent initial value is a missing field, never an empty string. The two
// are different statements and a caller must be able to tell them apart.
func TestSettingsSheetsKeepsAbsentInitialApartFromEmptyText(t *testing.T) {
	_, response := runSettingsSheets(t, settingsWorkspaceWithSheets(t, settingsCLIDocument))
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	var sawAbsent, sawStated bool
	for _, sheet := range response.Result.Sheets {
		for _, setting := range sheet.Settings {
			if setting.Name == "config.url" {
				sawAbsent = true
				if setting.Initial != "" {
					t.Errorf("config.url reported initial=%q, want no initial value", setting.Initial)
				}
			}
			if setting.Name == "standard" {
				sawStated = true
				if setting.Initial != "0.10" {
					t.Errorf("standard reported initial=%q, want 0.10", setting.Initial)
				}
			}
		}
	}
	if !sawAbsent || !sawStated {
		t.Fatalf("the fixtures did not exercise both cases: absent=%v stated=%v", sawAbsent, sawStated)
	}
}

// The projection states what it is not, every time, so a caller cannot read a
// per-sheet absence as a per-sheet qualification.
func TestSettingsSheetsStatesItsAuthorityLimits(t *testing.T) {
	_, response := runSettingsSheets(t, settingsWorkspaceWithSheets(t, settingsCLIDocument))
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	if len(response.Result.AuthorityLimits) == 0 {
		t.Fatal("no authorityLimits were reported")
	}
	joined := strings.Join(response.Result.AuthorityLimits, "\n")
	for _, want := range []string{"no current operational value", "read-only", "authoring candidate", "declared read time"} {
		if !strings.Contains(joined, want) {
			t.Errorf("authorityLimits does not state %q:\n%s", want, joined)
		}
	}
}

// A Workspace with no settings table projects an empty list, not a failure.
func TestSettingsSheetsWithNoTablesIsEmpty(t *testing.T) {
	code, response := runSettingsSheets(t, settingsWorkspaceWithSheets(t, ""))
	if code != 0 {
		t.Fatalf("exit=%d, want 0: %+v", code, response.Error)
	}
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	if len(response.Result.Sheets) != 0 {
		t.Fatalf("sheets=%+v, want none", response.Result.Sheets)
	}
}

// A sheet that names a type no source declares stops the Load, and the command
// reports a load failure rather than an empty result.
func TestSettingsSheetsReportsAnUndeclaredTypeAsALoadFailure(t *testing.T) {
	broken := strings.Replace(settingsCLIDocument, "| standard | std.decimal |", "| standard | std.nosuchtype |", 1)
	var out bytes.Buffer
	code, err := settingsSheetsJSON(&out, settingsWorkspaceWithSheets(t, broken), "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	var decoded settingsSheetsResponse
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("the failure was not JSON: %v\n%s", err, out.String())
	}
	if decoded.Error == nil || decoded.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("error=%+v, want WORKSPACE_LOAD_FAILED", decoded.Error)
	}
}

// settings-sheets requires -workspace and refuses -world.
func TestSettingsSheetsRequiresWorkspace(t *testing.T) {
	var out bytes.Buffer
	code, err := settingsSheetsJSON(&out, "", "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(out.String(), "requires -workspace") {
		t.Fatalf("the failure did not name the flag: %s", out.String())
	}

	out.Reset()
	code, err = settingsSheetsJSON(&out, "somewhere", "world.json", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2 for -world", code)
	}
}

// settings-sheets takes no positional arguments.
func TestSettingsSheetsRefusesPositionalArguments(t *testing.T) {
	var out bytes.Buffer
	code, err := settingsSheetsJSON(&out, settingsWorkspaceWithSheets(t, settingsCLIDocument), "", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(out.String(), "does not accept positional arguments") {
		t.Fatalf("the failure did not name the cause: %s", out.String())
	}
}
