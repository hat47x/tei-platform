package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/plugin"
)

// TestPluginPackageConformanceCLI pins the CLI boundary of
// `plugin-package-conformance`: the envelope, the ordered stages, the
// first-failure pointer and the guarantee that a refused stage stops the report
// below it.
func TestPluginPackageConformanceCLI(t *testing.T) {
	binary := sharedCLIBinary(t)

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

	materialize := func(version string) []byte {
		definition := plugin.Definition{
			ID:      core.MustCanonicalID("tei.runtime.conformant"),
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
				Locator: "plugins/conformant/" + version + "/plugin.tei",
				Digest:  "sha256:" + strings.Repeat("a", 64),
			}},
			Builder: plugin.BuilderIdentity{
				ID:              core.MustCanonicalID("tei.builder.package.seed"),
				Version:         "1.0.0",
				ContractVersion: "tei.plugin-build/v1",
				ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
			},
			Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/conformant/" + version + "/plugin.tei"},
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
	packagePath := filepath.Join(dir, "current.json")
	currentPath := filepath.Join(dir, "older.json")
	if err := os.WriteFile(packagePath, materialize("1.1.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(currentPath, materialize("1.0.0"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A byte-level refusal: the JSON is well-formed but not the canonical SB-1
	// serialization, so the first stage must fail and stop the report.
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
	write("tei.workspace.yaml", "workspace: plugin_package_conformance\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
	write("plugins/seed/1.0.0/plugin.tei", "plugin tei.runtime.seed v1.0.0 {\n    runtime builtin\n}\n")
	// The environment selects the package id but the Workspace does not declare
	// it: adopting the package is what would declare it.
	write("environments/development/environment.tei",
		"environment development {\n    plugin tei.runtime.seed ^1\n    plugin tei.runtime.conformant ^1\n}\n")
	// An environment that does not select the package at all.
	write("environments/other/environment.tei", "environment other {\n    plugin tei.runtime.seed ^1\n}\n")

	decode := func(raw []byte) (cliResultEnvelope, plugin.PackageConformance) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-package-conformance/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report plugin.PackageConformance
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a conformance report: %v", err)
			}
		}
		return envelope, report
	}

	// Positive case: bytes, declaration and environment all pass, and the
	// comparison is not applicable without -current.
	stdout, stderr := run(0, "plugin-package-conformance",
		"-package", packagePath, "-workspace", workspaceDir, "-environment", "development")
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if !report.Conformant || report.FirstFailure != "" {
		t.Fatalf("conformant package refused: firstFailure=%q stages=%+v", report.FirstFailure, report.Stages)
	}
	// The report now carries the signature stage between bytes and the
	// declaration. With no trust material it is honestly not-attempted, and the
	// comparison stays the last stage.
	if len(report.Stages) != 5 {
		t.Fatalf("stages=%d, want bytes/signature/declaration/environment/comparison", len(report.Stages))
	}
	if report.Stages[1].Stage != plugin.ConformanceStageSignature || report.Stages[1].Verdict != plugin.ConformanceNotAttempted {
		t.Fatalf("signature stage=%+v, want not-attempted without material", report.Stages[1])
	}
	if report.Stages[4].Verdict != plugin.ConformanceNotApplicable {
		t.Fatalf("comparison verdict=%s, want not-applicable without -current", report.Stages[4].Verdict)
	}

	// With -current the comparison stage runs and passes for a compatible upgrade.
	stdout, _ = run(0, "plugin-package-conformance",
		"-package", packagePath, "-current", currentPath,
		"-workspace", workspaceDir, "-environment", "development")
	_, withCurrent := decode(stdout)
	if withCurrent.Stages[4].Verdict != plugin.ConformancePassed {
		t.Fatalf("comparison verdict=%s codes=%v", withCurrent.Stages[4].Verdict, withCurrent.Stages[4].Codes)
	}

	// Refused bytes stop the report at the first stage.
	stdout, _ = run(0, "plugin-package-conformance",
		"-package", brokenPath, "-workspace", workspaceDir, "-environment", "development")
	envelope, broken := decode(stdout)
	if !envelope.OK {
		t.Fatalf("a refused package must stay ok: %+v", envelope)
	}
	if broken.Conformant || broken.FirstFailure != plugin.ConformanceStageBytes {
		t.Fatalf("firstFailure=%q, want the bytes stage", broken.FirstFailure)
	}
	if broken.Stages[0].Verdict != plugin.ConformanceFailed {
		t.Fatalf("bytes verdict=%s", broken.Stages[0].Verdict)
	}
	for _, stage := range broken.Stages[1:] {
		if stage.Verdict != plugin.ConformanceNotAttempted && stage.Verdict != plugin.ConformanceNotApplicable {
			t.Fatalf("stage %s derived a verdict from refused bytes: %s", stage.Stage, stage.Verdict)
		}
	}

	// An environment that does not select the package fails the environment
	// stage while the declaration stage still passes.
	stdout, _ = run(0, "plugin-package-conformance",
		"-package", packagePath, "-workspace", workspaceDir, "-environment", "other")
	_, unselected := decode(stdout)
	if unselected.Conformant {
		t.Fatal("an unselecting environment must not be conformant")
	}
	if unselected.FirstFailure != plugin.ConformanceStageEnvironment {
		t.Fatalf("firstFailure=%q, want the environment stage", unselected.FirstFailure)
	}
	if unselected.Stages[2].Verdict != plugin.ConformancePassed {
		t.Fatalf("declaration verdict=%s; the declaration itself is fine", unselected.Stages[2].Verdict)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-package-conformance")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing arguments: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-conformance", "-package", packagePath, "-workspace", workspaceDir)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -environment: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-conformance", "-package", packagePath,
		"-workspace", workspaceDir, "-environment", "no_such_environment")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != resultCodeUnknownEnvironment {
		t.Fatalf("unknown environment: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-conformance",
		"-package", filepath.Join(dir, "absent.json"), "-workspace", workspaceDir, "-environment", "development")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INPUT_LOAD_FAILED" {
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
		if record.Name != "plugin-package-conformance" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-package-conformance/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{
			"package": true, "current": true, "workspace": true,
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
		t.Fatal("tei commands does not advertise plugin-package-conformance")
	}
}
