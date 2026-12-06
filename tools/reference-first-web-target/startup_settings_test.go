//go:build (tei_order_only && !tei_repair_only) || (tei_repair_only && !tei_order_only)

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
	"tei/internal/workspace"
)

// settingsWorkspace writes a Workspace with one environment-owned sheet and
// returns the startup Input made from the Load result. It deliberately does not use reference/workspace:
// that Workspace's Model Revision is pinned by historical fixtures.
func settingsWorkspace(t *testing.T, document string) settingstartup.Input {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: startup_settings\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	if document != "" {
		files["semantic/app/settings.tei.md"] = document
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
		t.Fatalf("the settings Workspace did not load: %v", err)
	}
	return loaded.SettingsStartupInput()
}

const environmentSheetDocument = "# 設定\n\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | |\n"

const secretSheetDocument = "# 設定\n\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial | secret |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | | no |\n" +
	"| db.password | std.text | no | | yes |\n"

// envVariableFor states the mapping from a setting name to the process variable
// that carries it, so a deployment and the generated application agree.
func TestEnvVariableForStatesTheMapping(t *testing.T) {
	for _, tc := range []struct{ setting, want string }{
		{"db.url", "DB_URL"},
		{"sales_core.url", "SALES_CORE_URL"},
		{"page_size", "PAGE_SIZE"},
		{"page-size", "PAGE_SIZE"},
		{"Mixed.Case", "MIXED_CASE"},
	} {
		if got := envVariableFor(tc.setting); got != tc.want {
			t.Errorf("envVariableFor(%q) = %q, want %q", tc.setting, got, tc.want)
		}
	}
}

// The process source reads a value that is present and reports one that is
// absent as absent, which is different from the empty string.
func TestEnvironmentSourceFromProcess(t *testing.T) {
	t.Setenv("DB_URL", "postgres://localhost/sales")
	t.Setenv("DB_EMPTY", "")
	source := environmentSourceFromProcess([]string{"db.url", "db.empty"})

	value, ok := source.Lookup("db.url")
	if !ok || value.Text != "postgres://localhost/sales" || !value.Stated {
		t.Fatalf("db.url=%+v ok=%v", value, ok)
	}
	// A variable present with an empty value is stated.
	value, ok = source.Lookup("db.empty")
	if !ok || value.Text != "" || !value.Stated {
		t.Fatalf("db.empty=%+v ok=%v", value, ok)
	}
	// A variable that is not set is absent.
	if _, ok := source.Lookup("db.absent"); ok {
		t.Fatal("an unset variable was reported as present")
	}
}

// A Workspace with no environment-owned sheet needs no source, and asking for
// one is not a startup failure.
func TestStartupSettingsWithNoEnvironmentSheet(t *testing.T) {
	settings, err := resolveStartupSettings(settingsWorkspace(t, ""), nil, settingsenv.SecretDelivery(""))
	if err != nil {
		t.Fatalf("a Workspace with no environment sheet was refused: %v", err)
	}
	if settings.Startup.EnvironmentSheets != 0 {
		t.Fatalf("declared=%d, want 0", settings.Startup.EnvironmentSheets)
	}
}

// A Workspace that declares an environment-owned sheet and has no source is a
// startup failure: the application would serve with an unread configuration.
func TestStartupSettingsRefusesAMissingSource(t *testing.T) {
	_, err := resolveStartupSettings(settingsWorkspace(t, environmentSheetDocument), nil, settingsenv.SecretDelivery(""))
	if err == nil {
		t.Fatal("a missing deployment source was accepted")
	}
	if !strings.Contains(err.Error(), "no deployment source") {
		t.Fatalf("error=%q, want it to say no source was supplied", err)
	}
}

// A deployment that supplies every required value resolves.
func TestStartupSettingsResolvesACompleteDeployment(t *testing.T) {
	settings, err := resolveStartupSettings(
		settingsWorkspace(t, environmentSheetDocument),
		settingsenv.MapSource{"db.url": "postgres://localhost/sales"}, settingsenv.SecretDelivery(""))
	if err != nil {
		t.Fatalf("a complete deployment was refused: %v", err)
	}
	if settings.Startup.EnvironmentSheets != 1 {
		t.Fatalf("declared=%d, want 1", settings.Startup.EnvironmentSheets)
	}
	url, ok := settings.Startup.Environment.Lookup("db.url")
	if !ok || url.Value != "postgres://localhost/sales" {
		t.Fatalf("url=%+v ok=%v", url, ok)
	}
}

// A deployment missing a required environment value refuses to start.
func TestStartupSettingsRefusesAMissingRequiredValue(t *testing.T) {
	_, err := resolveStartupSettings(settingsWorkspace(t, environmentSheetDocument), settingsenv.MapSource{}, settingsenv.SecretDelivery(""))
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	if !strings.Contains(err.Error(), "db.url") {
		t.Fatalf("error=%q, want it to name db.url", err)
	}
}

// A secret collected from the plain process source is refused, because the
// process environment is visible in a process listing.
func TestStartupSettingsRefusesAPlainSecret(t *testing.T) {
	loaded := settingsWorkspace(t, secretSheetDocument)
	source := settingsenv.MapSource{"db.url": "postgres://x", "db.password": "hunter2"}
	_, err := resolveStartupSettings(loaded, source, settingsenv.SecretDelivery(""))
	if err == nil {
		t.Fatal("a plain secret was accepted")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the secret")
	}
	// The same deployment resolves when the caller vouches for the source.
	if _, err := resolveStartupSettings(loaded, source, settingsenv.SecretDeliveryHandle); err != nil {
		t.Fatalf("a vouchd secret was refused: %v", err)
	}
}

// startupEnvironmentSource returns nil when the Workspace declares no
// environment-owned sheet, so the caller does not carry a source it never uses.
func TestStartupEnvironmentSourceIsNilWithoutSheets(t *testing.T) {
	if source := startupEnvironmentSource(settingsWorkspace(t, "")); source != nil {
		t.Fatalf("source=%v, want nil", source)
	}
}
