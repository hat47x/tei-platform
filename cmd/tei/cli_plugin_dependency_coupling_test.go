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

// TestPluginDependencyCouplingCLI pins the CLI boundary of
// `plugin-dependency-coupling`: the envelope, the per-dependency capability
// attribution, and the guarantee that an unresolved dependency contributes no
// capability claim.
func TestPluginDependencyCouplingCLI(t *testing.T) {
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

	// A package that requires two dependencies: one present in the Workspace and
	// one absent. The present one provides capabilities the report must attribute.
	materializeWithRequires := func(requires []plugin.Requirement) []byte {
		definition := plugin.Definition{
			ID:       core.MustCanonicalID("tei.runtime.needs.coupling"),
			Version:  "1.0.0",
			Runtime:  plugin.Runtime{Kind: plugin.RuntimeBuiltin},
			Requires: requires,
		}
		plan := plugin.BuildPlan{
			FormatVersion:               plugin.BuildPlanFormatVersion,
			Plugin:                      plugin.Identity{ID: definition.ID, Version: definition.Version},
			PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(definition),
			Sources: []plugin.BuildSource{{
				Kind:    "plugin-definition",
				ID:      "source",
				Locator: "plugins/needs-coupling/1.0.0/plugin.tei",
				Digest:  "sha256:" + strings.Repeat("a", 64),
			}},
			Builder: plugin.BuilderIdentity{
				ID:              core.MustCanonicalID("tei.builder.package.seed"),
				Version:         "1.0.0",
				ContractVersion: "tei.plugin-build/v1",
				ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
			},
			Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/needs-coupling/1.0.0/plugin.tei"},
			OutputKind: plugin.BuildOutputPluginPackage,
			Target:     "plugin-package",
		}
		raw, err := plugin.MaterializePluginPackage(definition, plan)
		if err != nil {
			t.Fatalf("materialize: %v", err)
		}
		return raw
	}

	dir := t.TempDir()
	packagePath := filepath.Join(dir, "package.json")
	if err := os.WriteFile(packagePath, materializeWithRequires([]plugin.Requirement{
		{Plugin: core.MustCanonicalID("tei.runtime.provider.one"), CompatibleMajor: 1},
		{Plugin: core.MustCanonicalID("tei.runtime.absent.dep"), CompatibleMajor: 1},
	}), 0o644); err != nil {
		t.Fatal(err)
	}

	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	write := func(relative, content string) {
		path := filepath.Join(workspaceDir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: plugin_dependency_coupling\nformatVersion: 1\nsources:\n  - plugins\n")
	// The dependency provides two capabilities and one external requirement, so
	// the report has something concrete to attribute to it.
	write("plugins/provider-one/1.0.0/plugin.tei", `plugin tei.runtime.provider.one v1.0.0 {
    runtime builtin

    provides database-provider provider.one.db {
        provider postgres
    }

    provides editor-intelligence provider.one.editor {
        feature editor.sql_analysis
    }

    external host network provider-endpoint
}
`)

	decode := func(raw []byte) (cliResultEnvelope, pluginDependencyCouplingReport) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-dependency-coupling/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report pluginDependencyCouplingReport
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a coupling report: %v", err)
			}
		}
		return envelope, report
	}

	stdout, stderr := run(0, "plugin-dependency-coupling", "-package", packagePath, "-workspace", workspaceDir)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if len(report.Coupling.Rows) != 1 {
		t.Fatalf("coupling rows = %+v, want the one resolved dependency", report.Coupling.Rows)
	}
	row := report.Coupling.Rows[0]
	if row.Plugin != "tei.runtime.provider.one" {
		t.Fatalf("row plugin = %q", row.Plugin)
	}
	if len(row.Capabilities) != 2 {
		t.Fatalf("the dependency provides two capabilities, report says %v", row.Capabilities)
	}
	if len(row.ExternalRequirements) != 1 || !strings.Contains(row.ExternalRequirements[0], "provider-endpoint") {
		t.Fatalf("external requirements = %v", row.ExternalRequirements)
	}
	// The absent dependency is separated, and contributes no capability claim.
	if len(report.Coupling.UnresolvedRows) != 1 {
		t.Fatalf("unresolved rows = %+v", report.Coupling.UnresolvedRows)
	}
	if report.Coupling.UnresolvedRows[0].Plugin != "tei.runtime.absent.dep" {
		t.Fatalf("unresolved row = %+v", report.Coupling.UnresolvedRows[0])
	}
	if len(report.Coupling.UnresolvedRows[0].Capabilities) != 0 {
		t.Fatalf("an unresolved dependency must not claim capabilities: %v",
			report.Coupling.UnresolvedRows[0].Capabilities)
	}
	if len(report.Coupling.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}
	// The closure is carried beside the coupling so the two cannot disagree.
	if len(report.Closure.Nodes) == 0 {
		t.Fatal("the closure is missing from the report")
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-dependency-coupling")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-dependency-coupling", "-package", packagePath)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -workspace: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-dependency-coupling", "-package", packagePath, "-workspace", workspaceDir, "extra")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}

	// `tei commands` advertises the command.
	stdout, _ = run(0, "commands")
	var discovery struct {
		Commands []cliCommandRecord `json:"commands"`
	}
	if err := json.Unmarshal(stdout, &discovery); err != nil {
		t.Fatalf("commands JSON: %v", err)
	}
	found := false
	for _, record := range discovery.Commands {
		if record.Name != "plugin-dependency-coupling" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-dependency-coupling/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		all := append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...)
		for _, want := range []string{"package", "workspace", "world"} {
			if !containsString(all, want) {
				t.Fatalf("advertised flags missing %q: %v", want, all)
			}
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-dependency-coupling")
	}
}
