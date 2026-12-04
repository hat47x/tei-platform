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

// TestPluginDependencyClosureCLI pins the CLI boundary of
// `plugin-dependency-closure`: the envelope, the per-requirement states, the
// path that reached each requirement and the guarantee that one run reports every
// unsatisfied requirement rather than stopping at the first.
func TestPluginDependencyClosureCLI(t *testing.T) {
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

	// A package that requires two dependencies: one present in the Workspace, one
	// absent. The report must name both in a single run.
	materializeWithRequires := func(version string, requires []plugin.Requirement) []byte {
		definition := plugin.Definition{
			ID:       core.MustCanonicalID("tei.runtime.needs"),
			Version:  version,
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
				Locator: "plugins/needs/" + version + "/plugin.tei",
				Digest:  "sha256:" + strings.Repeat("a", 64),
			}},
			Builder: plugin.BuilderIdentity{
				ID:              core.MustCanonicalID("tei.builder.package.seed"),
				Version:         "1.0.0",
				ContractVersion: "tei.plugin-build/v1",
				ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
			},
			Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/needs/" + version + "/plugin.tei"},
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
	partialPath := filepath.Join(dir, "partial.json")
	if err := os.WriteFile(partialPath, materializeWithRequires("1.0.0", []plugin.Requirement{
		{Plugin: core.MustCanonicalID("tei.runtime.present"), CompatibleMajor: 1},
		{Plugin: core.MustCanonicalID("tei.runtime.absent"), CompatibleMajor: 1},
	}), 0o644); err != nil {
		t.Fatal(err)
	}
	completePath := filepath.Join(dir, "complete.json")
	if err := os.WriteFile(completePath, materializeWithRequires("1.0.0", []plugin.Requirement{
		{Plugin: core.MustCanonicalID("tei.runtime.present"), CompatibleMajor: 1},
	}), 0o644); err != nil {
		t.Fatal(err)
	}
	// A byte-level refusal: well-formed JSON, not the canonical serialization.
	brokenPath := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(brokenPath, []byte("{}\n"), 0o644); err != nil {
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
	write("tei.workspace.yaml", "workspace: plugin_dependency_closure\nformatVersion: 1\nsources:\n  - plugins\n")
	write("plugins/present/1.0.0/plugin.tei", "plugin tei.runtime.present v1.0.0 {\n    runtime builtin\n}\n")

	decode := func(raw []byte) (cliResultEnvelope, struct {
		SchemaVersion string                     `json:"schemaVersion"`
		Package       plugin.PackageVerification `json:"package"`
		Closure       *plugin.DependencyClosure  `json:"closure"`
		Reason        string                     `json:"reason"`
	}) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-dependency-closure/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report struct {
			SchemaVersion string                     `json:"schemaVersion"`
			Package       plugin.PackageVerification `json:"package"`
			Closure       *plugin.DependencyClosure  `json:"closure"`
			Reason        string                     `json:"reason"`
		}
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a dependency closure report: %v", err)
			}
		}
		return envelope, report
	}

	// A partially satisfiable closure reports both requirements in one run.
	stdout, stderr := run(0, "plugin-dependency-closure",
		"-package", partialPath, "-workspace", workspaceDir)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if !report.Package.Verified {
		t.Fatalf("package bytes refused: %+v", report.Package.Findings)
	}
	if report.Closure == nil {
		t.Fatal("a verified package must carry a closure")
	}
	if report.Closure.Complete {
		t.Fatal("a closure with a missing entry must not be complete")
	}
	if report.Closure.Direct != 2 {
		t.Fatalf("direct=%d, want both direct requirements", report.Closure.Direct)
	}
	if len(report.Closure.Missing) != 1 || report.Closure.Missing[0] != "tei.runtime.absent" {
		t.Fatalf("missing=%v", report.Closure.Missing)
	}
	states := map[string]string{}
	for _, node := range report.Closure.Nodes {
		states[node.Plugin] = node.State
	}
	if states["tei.runtime.present"] != plugin.ClosureSatisfied {
		t.Fatalf("present state=%q", states["tei.runtime.present"])
	}
	if states["tei.runtime.absent"] != plugin.ClosureMissing {
		t.Fatalf("absent state=%q", states["tei.runtime.absent"])
	}
	if len(report.Closure.NotEstablished) == 0 {
		t.Fatal("the closure must name what it does not claim")
	}

	// A fully satisfiable closure is complete.
	stdout, _ = run(0, "plugin-dependency-closure",
		"-package", completePath, "-workspace", workspaceDir)
	_, complete := decode(stdout)
	if complete.Closure == nil || !complete.Closure.Complete {
		t.Fatalf("complete closure refused: %+v", complete.Closure)
	}
	if complete.Closure.Direct != 1 || len(complete.Closure.Missing) != 0 {
		t.Fatalf("complete closure = %+v", complete.Closure)
	}

	// Refused bytes do not get walked, and the report says why.
	stdout, _ = run(0, "plugin-dependency-closure", "-package", brokenPath, "-workspace", workspaceDir)
	envelope, broken := decode(stdout)
	if !envelope.OK {
		t.Fatalf("a refused package must stay ok: %+v", envelope)
	}
	if broken.Closure != nil {
		t.Fatal("a refused package must not produce a closure")
	}
	if broken.Reason == "" {
		t.Fatal("the refusal must state why the closure was not walked")
	}
	if broken.Package.Verified {
		t.Fatal("the package must be reported as refused")
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-dependency-closure")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-dependency-closure", "-package", partialPath)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -workspace: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-dependency-closure", "-package", partialPath, "-workspace", workspaceDir, "extra")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-dependency-closure",
		"-package", filepath.Join(dir, "absent.json"), "-workspace", workspaceDir)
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
		if record.Name != "plugin-dependency-closure" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-dependency-closure/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{"package": true, "workspace": true, "world": true}
		for _, name := range append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...) {
			delete(want, name)
		}
		if len(want) != 0 {
			t.Fatalf("advertised flags are missing %v (required=%v optional=%v)",
				want, record.RequiredFlags, record.OptionalFlags)
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-dependency-closure")
	}
}
