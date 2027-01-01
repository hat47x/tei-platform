package targetgen_test

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// A generated server reads the environment-owned settings before it binds, by
// the reference Host's rules (tools/reference-first-web-target,
// TestCombinedWebTargetChecksTheEnvironmentSettingsBeforeBinding). A usable
// configuration goes on to the bind, which the held address then refuses.
func TestTheGeneratedServerChecksTheEnvironmentSettingsBeforeBinding(t *testing.T) {
	held, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	const listening = "address already in use"
	const row = "| startup.limit | std.integer | yes | | no |\n"
	for _, tc := range []struct {
		name, rows string
		starts     []struct{ value, want string } // an empty value is not stated
	}{
		{"required integer", row, []struct{ value, want string }{{"", "STARTUP_LIMIT"}, {"old-value", "std.integer"}, {"20", listening}}},
		{"optional", strings.Replace(row, "yes", "no", 1), []struct{ value, want string }{{"", listening}, {"old-value", "std.integer"}}},
		{"secret", "| startup.limit | std.text | no | | yes |\n", []struct{ value, want string }{{"", listening}, {"old-value", "secret"}}},
		{"two settings, one variable", row + strings.Replace(row, ".limit", "-limit", 1), []struct{ value, want string }{{"20", "startup-limit"}}},
		{"declared list", strings.Replace(row, "std.integer", "startup_check.startup_mode", 1),
			[]struct{ value, want string }{{"old-value", "does not list"}, {"readonly", listening}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := copyReferenceWorkspace(t)
			for name, text := range map[string]string{
				"startup_check.tei.md": "# 設定\n\n<!-- tei: settings app.startup_check owner=environment refresh=restart -->\n" +
					"| setting | type | required | initial | secret |\n| --- | --- | --- | --- | --- |\n" + tc.rows,
				"startup_mode.tei": "namespace startup_check\ntype startup_mode from std.text values { \"normal\" \"readonly\" }\n",
			} {
				if err := os.WriteFile(filepath.Join(root, "semantic", name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{"sales.order_line.quantity_positive"}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := app.PlanWithOptions(filepath.Join(t.TempDir(), "out"), targetgen.PublicationOptions{}); err != nil {
				t.Fatalf("the generation cannot be published: %v", err)
			}
			dropped := app
			dropped.Files = slices.DeleteFunc(slices.Clone(app.Files), func(file record.FileContent) bool { return file.Path == "settings.go" })
			if _, err := dropped.PlanWithOptions(filepath.Join(t.TempDir(), "out"), targetgen.PublicationOptions{}); err == nil {
				t.Error("a generation without its settings check was accepted")
			}
			binary := defaultFromBinary(t, app)
			for _, start := range tc.starts {
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				cmd := exec.CommandContext(ctx, binary, "-serve")
				cmd.Env = append(envWithout(os.Environ(), "STARTUP_LIMIT"), "TEI_TARGET_ADDR="+held.Addr().String())
				if start.value != "" {
					cmd.Env = append(cmd.Env, "STARTUP_LIMIT="+start.value)
				}
				out, err := cmd.CombinedOutput()
				cancel()
				bound := strings.Contains(string(out), held.Addr().String())
				if err == nil || bound != (start.want == listening) || strings.Contains(string(out), "old-value") ||
					(!bound && !strings.Contains(string(out), start.want)) {
					t.Errorf("value %q: want %q without the value, got %v: %s", start.value, start.want, err, out)
				}
			}
		})
	}
}

// A screen that shows settings-derived initial values names every missing
// setting at once: the shared check runs before the screen reads its own two.
func TestTheGeneratedScreenNamesEveryMissingSettingAtOnce(t *testing.T) {
	app, err := targetgen.Generate(targetgen.Options{
		Root:                 defaultFromSettingsWorkspace(t),
		ReaderID:             "sales_core/sales_core.order/find_open/sql/postgres",
		InitialFilterPattern: "order_entry.find_open",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, defaultFromBinary(t, app), "-serve")
	cmd.Env = append(envWithout(os.Environ(), "BUSINESSDATE", "FROMOFFSETDAYS"), "TEI_TARGET_ADDR=127.0.0.1:0")
	out, err := cmd.CombinedOutput()
	if err == nil || ctx.Err() != nil || !strings.Contains(string(out), "BUSINESSDATE") || !strings.Contains(string(out), "FROMOFFSETDAYS") {
		t.Fatalf("want one refusal naming both settings, got %v: %s", err, out)
	}
}

// A Workspace that leaves no setting to the environment generates no check.
func TestAWorkspaceWithoutEnvironmentSettingsGeneratesNoCheck(t *testing.T) {
	app, err := targetgen.Generate(targetgen.Options{Root: copyReferenceWorkspace(t), Rules: []string{"sales.order_line.quantity_positive"}})
	if err != nil {
		t.Fatal(err)
	}
	if paths := filePaths(app); slices.Contains(paths, "settings.go") || strings.Contains(generatedFile(t, app, "app.go"), "checkStartupSettings") {
		t.Fatalf("unexpected settings check in %v", paths)
	}
}
