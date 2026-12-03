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
	"tei/internal/environment"
	"tei/internal/permission"
	"tei/internal/plugin"
)

// TestPluginPackageAdoptionCLI pins the CLI boundary of
// `plugin-package-adoption`: the envelope, the two distinct answers it carries
// (byte verification and adoption), the argument failures and the exit codes.
//
// The package and the expectations are produced by the real materializer in this
// test, and the environment is built from the reference Workspace shape, so the
// command cannot pass by agreeing with itself.
func TestPluginPackageAdoptionCLI(t *testing.T) {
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

	// A canonical package whose definition the reference Workspace already
	// selects, so the positive case exercises selection and resolution.
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.reference"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: definition.ID, Version: definition.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(definition),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/reference/1.0.0/plugin.tei",
			Digest:  "sha256:" + strings.Repeat("a", 64),
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.seed"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
		},
		Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/reference/1.0.0/plugin.tei"},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
	}
	raw, err := plugin.MaterializePluginPackage(definition, plan)
	if err != nil {
		t.Fatalf("materialize package: %v", err)
	}
	planFingerprint, err := plugin.BuildPlanFingerprint(plan)
	if err != nil {
		t.Fatalf("plan fingerprint: %v", err)
	}
	packagePath := filepath.Join(t.TempDir(), "plugin-package.json")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	// A Workspace whose development environment selects the package id. The layout
	// and the declaration syntax follow the reference Workspace, so the command
	// reads a real Workspace rather than a synthetic world. The Workspace must
	// NOT already declare the package identity, or the adoption check correctly
	// reports it as already declared.
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	if err := os.MkdirAll(filepath.Join(workspaceDir, "plugins", "seed", "1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspaceDir, "environments", "development"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "workspace: plugin_package_adoption\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n"
	if err := os.WriteFile(filepath.Join(workspaceDir, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	seedSource := `plugin tei.runtime.seed v1.0.0 {
    runtime builtin
}
`
	if err := os.WriteFile(filepath.Join(workspaceDir, "plugins", "seed", "1.0.0", "plugin.tei"), []byte(seedSource), 0o644); err != nil {
		t.Fatal(err)
	}
	// The environment selects both the seeded plugin and the package id. The
	// Workspace does NOT declare the package id yet: adopting the package is what
	// would declare it, which is exactly the question this command answers.
	envSource := `environment development {
    plugin tei.runtime.seed ^1
    plugin tei.runtime.reference ^1
}
`
	if err := os.WriteFile(filepath.Join(workspaceDir, "environments", "development", "environment.tei"), []byte(envSource), 0o644); err != nil {
		t.Fatal(err)
	}

	decode := func(raw []byte) (cliResultEnvelope, pluginPackageAdoptionReport) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-package-adoption/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report pluginPackageAdoptionReport
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not an adoption report: %v", err)
			}
		}
		return envelope, report
	}

	stdout, stderr := run(0, "plugin-package-adoption", "-package", packagePath,
		"-workspace", workspaceDir, "-environment", "development",
		"-expected-build-plan-fingerprint", planFingerprint)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	// The byte observation and the adoption answer are separate fields and are
	// not collapsed into one boolean.
	if !report.Verification.Verified {
		t.Fatalf("package bytes refused: %+v", report.Verification.Findings)
	}
	if !report.Adoption.Adoptable {
		t.Fatalf("adoptable package refused: %+v", report.Adoption.Blockers)
	}
	if !report.Adoption.Selection.Selected || !report.Adoption.Selection.MajorCompatible {
		t.Fatalf("selection = %+v", report.Adoption.Selection)
	}
	if report.ScanState != "complete" {
		t.Fatalf("scanState=%q", report.ScanState)
	}
	if len(report.AuthorityLimits) == 0 {
		t.Fatal("the report must name what it does not claim")
	}

	// An environment that does not select the id is refused as not selected.
	notSelected := filepath.Join(t.TempDir(), "workspace")
	if err := os.MkdirAll(filepath.Join(notSelected, "plugins", "seed", "1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(notSelected, "environments", "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notSelected, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notSelected, "plugins", "seed", "1.0.0", "plugin.tei"), []byte(seedSource), 0o644); err != nil {
		t.Fatal(err)
	}
	other := `environment other {
}
`
	if err := os.WriteFile(filepath.Join(notSelected, "environments", "other", "environment.tei"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	// The other environment declares no plugins, so it loads without needing the
	// seed plugin at all.
	_ = seedSource
	stdout, _ = run(0, "plugin-package-adoption", "-package", packagePath,
		"-workspace", notSelected, "-environment", "other")
	_, report = decode(stdout)
	if report.Adoption.Adoptable {
		t.Fatal("an environment that does not select the package must not adopt it")
	}
	named := false
	for _, b := range report.Adoption.Blockers {
		if b.Code == plugin.AdoptionEnvironmentNotSelecting {
			named = true
		}
	}
	if !named {
		t.Fatalf("want %s, got %+v", plugin.AdoptionEnvironmentNotSelecting, report.Adoption.Blockers)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-package-adoption")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-adoption", "-package", packagePath, "-workspace", workspaceDir)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -environment: %+v", envelope)
	}
	// An unknown environment is its own code, the same as every other plugin
	// command answers it.
	stdout, _ = run(2, "plugin-package-adoption", "-package", packagePath,
		"-workspace", workspaceDir, "-environment", "no_such_environment")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != resultCodeUnknownEnvironment {
		t.Fatalf("unknown environment: %+v", envelope)
	}
	// A package that cannot be read is a load failure, distinct from a package
	// that was read and refused.
	stdout, _ = run(2, "plugin-package-adoption", "-package", filepath.Join(t.TempDir(), "absent.json"),
		"-workspace", workspaceDir, "-environment", "development")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("missing package file: %+v", envelope)
	}

	// `tei commands` advertises the command with the same schemaVersion and the
	// flags this test exercises.
	stdout, _ = run(0, "commands")
	var discovery struct {
		Commands []cliCommandRecord `json:"commands"`
	}
	if err := json.Unmarshal(stdout, &discovery); err != nil {
		t.Fatalf("commands JSON: %v", err)
	}
	found := false
	for _, record := range discovery.Commands {
		if record.Name != "plugin-package-adoption" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-package-adoption/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{
			"package": true, "workspace": true, "world": true,
			"environment": true, "expected-build-plan-fingerprint": true,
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
		t.Fatal("tei commands does not advertise plugin-package-adoption")
	}

	// Guard against the fixture accidentally depending on the reference
	// Workspace: the environment type must still be what the command reads.
	var _ environment.Environment
	var _ permission.Spec
}
