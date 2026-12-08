package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/settingsenv"
)

// environmentSettingsDocument declares one environment-owned sheet and one
// design-owned sheet. Only the environment one is the deployment's to supply.
const environmentSettingsDocument = "# 設定の表\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 |\n" +
	"\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial | secret |\n" +
	"| --- | --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | | no |\n" +
	"| db.pool_size | std.integer | no | | no |\n" +
	"| db.password | std.text | no | | yes |\n"

// environmentSettingsWorkspace writes a Workspace with the settings document.
func environmentSettingsWorkspace(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: settings_env\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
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

// Only environment-owned sheets reach the deployment. A design-owned sheet is
// not the deployment's to supply, and passing it would let a deployment
// override a value the design fixed.
func TestEnvironmentSheetsIncludeOnlyEnvironmentOwned(t *testing.T) {
	loaded, err := Load(environmentSettingsWorkspace(t, environmentSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	sheets := loaded.EnvironmentSheets()
	if len(sheets) != 1 {
		t.Fatalf("sheets=%d, want only the environment-owned one: %+v", len(sheets), sheets)
	}
	if string(sheets[0].Sheet) != "app.connection" {
		t.Fatalf("sheet=%q, want app.connection", sheets[0].Sheet)
	}
	if len(sheets[0].Settings) != 3 {
		t.Fatalf("settings=%+v", sheets[0].Settings)
	}
	// The projection carries no value: the design states none for an
	// environment-owned setting, and the deployment supplies it.
	for _, setting := range sheets[0].Settings {
		if setting.Name == "" || setting.Type == "" {
			t.Fatalf("setting=%+v", setting)
		}
	}
}

// A deployment that states every required value resolves through the Workspace.
func TestResolveEnvironmentOfACompleteDeployment(t *testing.T) {
	loaded, err := Load(environmentSettingsWorkspace(t, environmentSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	result, err := loaded.ResolveEnvironment(
		settingsenv.MapSource{"db.url": "postgres://localhost/sales", "db.pool_size": "20"},
		settingsenv.Options{})
	if err != nil {
		t.Fatalf("a complete deployment was refused: %v", err)
	}
	url, ok := result.Lookup("db.url")
	if !ok || url.Value != "postgres://localhost/sales" {
		t.Fatalf("db.url=%+v ok=%v", url, ok)
	}
	// The design-owned setting is not resolved from the deployment at all.
	if _, ok := result.Lookup("standard"); ok {
		t.Fatal("a design-owned setting was resolved from the deployment")
	}
}

// A deployment that omits a required environment value cannot start.
func TestResolveEnvironmentRefusesMissingRequired(t *testing.T) {
	loaded, err := Load(environmentSettingsWorkspace(t, environmentSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	_, err = loaded.ResolveEnvironment(settingsenv.MapSource{"db.pool_size": "20"}, settingsenv.Options{})
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	if !strings.Contains(err.Error(), "db.url") {
		t.Fatalf("error=%q, want it to name db.url", err)
	}
}

// A secret must come through a vouchd channel; a plain map is refused.
func TestResolveEnvironmentRefusesPlainSecret(t *testing.T) {
	loaded, err := Load(environmentSettingsWorkspace(t, environmentSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	_, err = loaded.ResolveEnvironment(
		settingsenv.MapSource{"db.url": "postgres://x", "db.password": "hunter2"},
		settingsenv.Options{})
	if err == nil {
		t.Fatal("a plain secret was accepted")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the secret")
	}
	// The same deployment resolves when the caller vouches for the source.
	if _, err := loaded.ResolveEnvironment(
		settingsenv.MapSource{"db.url": "postgres://x", "db.password": "hunter2"},
		settingsenv.Options{SecretDelivery: settingsenv.SecretDeliveryHandle}); err != nil {
		t.Fatalf("a vouchd secret was refused: %v", err)
	}
}

// A Workspace with no environment-owned sheet has nothing to resolve, and that
// is not a refusal.
func TestResolveEnvironmentWithNoEnvironmentSheet(t *testing.T) {
	document := "# 設定\n\n" +
		"<!-- tei: settings sales.tax_rate -->\n" +
		"| setting | type | required | initial |\n" +
		"| --- | --- | --- | --- |\n" +
		"| standard | std.decimal | yes | 0.10 |\n"
	loaded, err := Load(environmentSettingsWorkspace(t, document))
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.EnvironmentSheets()) != 0 {
		t.Fatalf("sheets=%+v", loaded.EnvironmentSheets())
	}
	result, err := loaded.ResolveEnvironment(settingsenv.MapSource{}, settingsenv.Options{})
	if err != nil {
		t.Fatalf("an environment with no sheet was refused: %v", err)
	}
	if len(result.Sheets) != 0 {
		t.Fatalf("result=%+v", result)
	}
}

// DeclaredSettingNames covers every sheet's settings, whatever their owner.
func TestDeclaredSettingNamesCoversEverySheet(t *testing.T) {
	loaded, err := Load(environmentSettingsWorkspace(t, environmentSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	names := loaded.DeclaredSettingNames()
	for _, want := range []string{"standard", "db.url", "db.pool_size", "db.password"} {
		if !names[want] {
			t.Errorf("%q is missing from the declared names: %v", want, names)
		}
	}
	if names["nosuch"] {
		t.Error("an undeclared name is reported as declared")
	}
}
