package settingstartup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/settingsenv"
	"tei/internal/settingstartup"
	"tei/internal/workspace"
)

// settingsWorkspace writes a Workspace with the given settings document and
// returns the startup Input made from the Load result. It deliberately does not use reference/workspace:
// that Workspace's Model Revision is pinned by historical fixtures, and a
// settings document would move it for a reason unrelated to those fixtures.
func settingsWorkspace(t *testing.T, document string) settingstartup.Input {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{}
	if document != "" {
		files["semantic/app/settings.tei.md"] = document
	}
	// The manifest must exist even with no settings document.
	files["tei.workspace.yaml"] = "workspace: settingstartup\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"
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

const designOnly = "# 設定\n\n" +
	"<!-- tei: settings sales.tax_rate -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| standard | std.decimal | yes | 0.10 |\n"

const environmentSheet = "# 設定\n\n" +
	"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| db.url | std.text | yes | |\n"

const operationSheet = "# 設定\n\n" +
	"<!-- tei: settings sales.return_reason owner=operation refresh=5m -->\n" +
	"| setting | type | required | initial |\n" +
	"| --- | --- | --- | --- |\n" +
	"| damaged | std.text | yes | 破損 |\n"

// A Workspace with only design values needs no deployment source and passes.
func TestRunWithDesignOnly(t *testing.T) {
	result, err := settingstartup.Run(settingsWorkspace(t, designOnly), settingstartup.Options{})
	if err != nil {
		t.Fatalf("a design-only Workspace was refused: %v", err)
	}
	if !result.Checked() {
		t.Error("a loaded Workspace is reported as un-checked")
	}
	if result.DesignSheets != 1 || result.EnvironmentSheets != 0 || result.OperationSheets != 0 {
		t.Fatalf("counts=%+v", result)
	}
	// A design-only application says so rather than claiming it resolved
	// deployment settings.
	if !strings.Contains(result.Summary(), "nothing for the deployment") {
		t.Fatalf("summary=%q", result.Summary())
	}
}

// An environment-owned sheet with no source is a startup failure.
func TestRunRefusesAMissingSource(t *testing.T) {
	_, err := settingstartup.Run(settingsWorkspace(t, environmentSheet), settingstartup.Options{})
	if err == nil {
		t.Fatal("a missing deployment source was accepted")
	}
	if !strings.Contains(err.Error(), "no deployment source") {
		t.Fatalf("error=%q", err)
	}
}

// A deployment that supplies every required value resolves.
func TestRunResolvesACompleteDeployment(t *testing.T) {
	result, err := settingstartup.Run(settingsWorkspace(t, environmentSheet), settingstartup.Options{
		Source: settingsenv.MapSource{"db.url": "postgres://localhost/sales"},
	})
	if err != nil {
		t.Fatalf("a complete deployment was refused: %v", err)
	}
	if result.EnvironmentSheets != 1 {
		t.Fatalf("environmentSheets=%d", result.EnvironmentSheets)
	}
	url, ok := result.Environment.Lookup("db.url")
	if !ok || url.Value != "postgres://localhost/sales" {
		t.Fatalf("url=%+v ok=%v", url, ok)
	}
}

// A deployment missing a required value refuses to start.
func TestRunRefusesAMissingRequiredValue(t *testing.T) {
	_, err := settingstartup.Run(settingsWorkspace(t, environmentSheet), settingstartup.Options{
		Source: settingsenv.MapSource{},
	})
	if err == nil {
		t.Fatal("a deployment missing a required value was accepted")
	}
	if !strings.Contains(err.Error(), "db.url") {
		t.Fatalf("error=%q, want it to name db.url", err)
	}
}

// An operation-owned sheet is counted but its value is not read: it is read per
// operation, and its absence is not a startup failure.
func TestRunCountsOperationSheetsWithoutReadingThem(t *testing.T) {
	result, err := settingstartup.Run(settingsWorkspace(t, operationSheet), settingstartup.Options{})
	if err != nil {
		t.Fatalf("an operation-only Workspace was refused: %v", err)
	}
	if result.OperationSheets != 1 {
		t.Fatalf("operationSheets=%d, want 1", result.OperationSheets)
	}
	if result.EnvironmentSheets != 0 {
		t.Fatalf("environmentSheets=%d, want 0", result.EnvironmentSheets)
	}
	// Nothing was read from a store, because no store was supplied and none is
	// needed for a startup check.
	if len(result.Environment.Sheets) != 0 {
		t.Fatalf("environment result=%+v, want empty", result.Environment)
	}
}

// A frozen-World caller passes a zero Input and is told the check did not
// run, rather than that it passed.
func TestRunReportsAFrozenWorldAsUnchecked(t *testing.T) {
	result, err := settingstartup.Run(settingstartup.Input{}, settingstartup.Options{})
	if err != nil {
		t.Fatalf("a zero Input was refused: %v", err)
	}
	if !result.FrozenWorld {
		t.Fatal("a zero Input is not reported as a frozen World")
	}
	if result.Checked() {
		t.Fatal("a frozen World is reported as checked")
	}
	if !strings.Contains(result.Summary(), "no Workspace") {
		t.Fatalf("summary=%q, want it to say there was no Workspace", result.Summary())
	}
}

// A secret collected through a plain source is refused, and the error carries
// no value.
func TestRunRefusesAPlainSecret(t *testing.T) {
	document := "# 設定\n\n" +
		"<!-- tei: settings app.connection owner=environment refresh=restart -->\n" +
		"| setting | type | required | initial | secret |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| db.url | std.text | yes | | no |\n" +
		"| db.password | std.text | no | | yes |\n"
	source := settingsenv.MapSource{"db.url": "postgres://x", "db.password": "hunter2"}
	_, err := settingstartup.Run(settingsWorkspace(t, document), settingstartup.Options{Source: source})
	if err == nil {
		t.Fatal("a plain secret was accepted")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Fatal("the error contains the secret")
	}
	// The same deployment resolves when the caller vouches for the source.
	if _, err := settingstartup.Run(settingsWorkspace(t, document), settingstartup.Options{
		Source: source, SecretDelivery: settingsenv.SecretDeliveryHandle,
	}); err != nil {
		t.Fatalf("a vouchd secret was refused: %v", err)
	}
}

// The summary names counts, never a value, so a startup log does not become a
// configuration dump.
func TestSummaryCarriesNoValue(t *testing.T) {
	result, err := settingstartup.Run(settingsWorkspace(t, environmentSheet), settingstartup.Options{
		Source: settingsenv.MapSource{"db.url": "postgres://user:hunter2@localhost/sales"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Summary(), "hunter2") {
		t.Fatalf("summary=%q contains a value", result.Summary())
	}
}
