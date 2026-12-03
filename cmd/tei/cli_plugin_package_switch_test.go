package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

// TestPluginPackageSwitchCLI pins the CLI boundary of `plugin-package-switch`:
// the envelope, the four separate answers it carries (current bytes, target
// bytes, target adoption, the comparison itself), the argument failures and the
// exit codes.
func TestPluginPackageSwitchCLI(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	run := func(expectedCode int, args ...string) ([]byte, []byte) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != expectedCode {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q", args, got, expectedCode, stdout.String(), stderr.String())
		}
		return stdout.Bytes(), stderr.Bytes()
	}

	// Two canonical packages of the same plugin at different versions.
	materialize := func(version string) []byte {
		definition := plugin.Definition{
			ID:      core.MustCanonicalID("tei.runtime.switchable"),
			Version: version,
			Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		}
		plan := plugin.BuildPlan{
			FormatVersion:               plugin.BuildPlanFormatVersion,
			Plugin:                      plugin.Identity{ID: definition.ID, Version: definition.Version},
			PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(definition),
			Sources: []plugin.BuildSource{{
				Kind:    "plugin-definition",
				ID:      "source",
				Locator: "plugins/switchable/" + version + "/plugin.tei",
				Digest:  "sha256:" + strings.Repeat("a", 64),
			}},
			Builder: plugin.BuilderIdentity{
				ID:              core.MustCanonicalID("tei.builder.package.seed"),
				Version:         "1.0.0",
				ContractVersion: "tei.plugin-build/v1",
				ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
			},
			Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/switchable/" + version + "/plugin.tei"},
			OutputKind: plugin.BuildOutputPluginPackage,
			Target:     "plugin-package",
		}
		raw, err := plugin.MaterializePluginPackage(definition, plan)
		if err != nil {
			t.Fatalf("materialize %s: %v", version, err)
		}
		return raw
	}
	dir := t.TempDir()
	currentPath := filepath.Join(dir, "current.json")
	targetPath := filepath.Join(dir, "target.json")
	if err := os.WriteFile(currentPath, materialize("1.0.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetPath, materialize("1.1.0"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A Workspace that selects the plugin but does not declare it: the switch
	// comparison is exactly the question of whether adopting the target would
	// work.
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	if err := os.MkdirAll(filepath.Join(workspaceDir, "plugins", "seed", "1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspaceDir, "environments", "development"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "workspace: plugin_package_switch\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n"
	if err := os.WriteFile(filepath.Join(workspaceDir, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	seed := "plugin tei.runtime.seed v1.0.0 {\n    runtime builtin\n}\n"
	if err := os.WriteFile(filepath.Join(workspaceDir, "plugins", "seed", "1.0.0", "plugin.tei"), []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	envSource := "environment development {\n    plugin tei.runtime.seed ^1\n    plugin tei.runtime.switchable ^1\n}\n"
	if err := os.WriteFile(filepath.Join(workspaceDir, "environments", "development", "environment.tei"), []byte(envSource), 0o644); err != nil {
		t.Fatal(err)
	}

	decode := func(raw []byte) (cliResultEnvelope, pluginPackageSwitchReport) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-package-switch/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report pluginPackageSwitchReport
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a switch report: %v", err)
			}
		}
		return envelope, report
	}

	stdout, stderr := run(0, "plugin-package-switch",
		"-current", currentPath, "-target", targetPath,
		"-workspace", workspaceDir, "-environment", "development")
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	// The four answers are separate fields and are not collapsed.
	if !report.Current.Verified || !report.Target.Verified {
		t.Fatalf("package bytes refused: current=%+v target=%+v",
			report.Current.Findings, report.Target.Findings)
	}
	if !report.Switch.Switchable {
		t.Fatalf("compatible upgrade refused: %+v", report.Switch.Findings)
	}
	if report.Switch.Current != "tei.runtime.switchable@1.0.0" ||
		report.Switch.Target != "tei.runtime.switchable@1.1.0" {
		t.Fatalf("identities = %q -> %q", report.Switch.Current, report.Switch.Target)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("the report must name what it does not claim")
	}

	// Comparing a package with itself is refused as having nothing to switch to.
	stdout, _ = run(0, "plugin-package-switch",
		"-current", currentPath, "-target", currentPath,
		"-workspace", workspaceDir, "-environment", "development")
	_, same := decode(stdout)
	if same.Switch.Switchable {
		t.Fatal("identical bytes must not be switchable")
	}
	named := false
	for _, f := range same.Switch.Findings {
		if f.Code == plugin.SwitchSameBytes {
			named = true
		}
	}
	if !named {
		t.Fatalf("want %s, got %+v", plugin.SwitchSameBytes, same.Switch.Findings)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-package-switch")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing arguments: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-switch", "-current", currentPath, "-target", targetPath,
		"-workspace", workspaceDir)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -environment: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-switch", "-current", currentPath, "-target", targetPath,
		"-workspace", workspaceDir, "-environment", "no_such_environment")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != resultCodeUnknownEnvironment {
		t.Fatalf("unknown environment: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-switch",
		"-current", filepath.Join(dir, "absent.json"), "-target", targetPath,
		"-workspace", workspaceDir, "-environment", "development")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("missing package file: %+v", envelope)
	}

	// `tei commands` advertises the command with the flags this test exercises.
	stdout, _ = run(0, "commands")
	var discovery struct {
		Commands []cliCommandRecord `json:"commands"`
	}
	if err := json.Unmarshal(stdout, &discovery); err != nil {
		t.Fatalf("commands JSON: %v", err)
	}
	found := false
	for _, record := range discovery.Commands {
		if record.Name != "plugin-package-switch" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-package-switch/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{
			"current": true, "target": true, "workspace": true,
			"world": true, "environment": true,
		}
		for _, name := range append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...) {
			delete(want, name)
		}
		if len(want) != 0 {
			t.Fatalf("advertised flags are missing %v (required=%v optional=%v)",
				want, record.RequiredFlags, record.OptionalFlags)
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-package-switch")
	}
}
