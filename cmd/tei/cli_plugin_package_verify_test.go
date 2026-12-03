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

// TestPluginPackageVerifyCLI pins the CLI boundary of `plugin-package-verify`:
// the envelope shape, the argument failures, the exit codes and the guarantee
// that a refused package is still a completed observation rather than a
// process failure.
//
// The package bytes under test are produced by MaterializePluginPackage in this
// test, and the expectations are computed here from the plan, so the CLI cannot
// pass by agreeing with itself.
func TestPluginPackageVerifyCLI(t *testing.T) {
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

	// A canonical package and the expectations computed from the same plan.
	definition := plugin.Definition{
		ID:      cidOf(t, "tei.runtime.reference"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind: plugin.CapabilityDeploymentExecutor,
			ID:   cidOf(t, "runtime.reference"),
		}},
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
			ID:              cidOf(t, "tei.builder.package.seed"),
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

	decode := func(raw []byte) cliResultEnvelope {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-package-verify/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		return envelope
	}

	// Positive: canonical bytes with every expectation matching.
	stdout, stderr := run(0, "plugin-package-verify", "-package", packagePath,
		"-expected-build-plan-fingerprint", planFingerprint,
		"-expected-definition-fingerprint", plugin.BuildDefinitionFingerprint(definition),
		"-expected-artifact-digest", plugin.BuildOutputDigest(raw))
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope := decode(stdout)
	if !envelope.OK || envelope.Result == nil {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	resultJSON, err := json.Marshal(envelope.Result)
	if err != nil {
		t.Fatalf("re-encode result: %v", err)
	}
	var verification plugin.PackageVerification
	if err := json.Unmarshal(resultJSON, &verification); err != nil {
		t.Fatalf("result is not a package verification: %v", err)
	}
	if !verification.Verified || len(verification.Findings) != 0 {
		t.Fatalf("canonical package refused: %+v", verification)
	}
	if verification.SchemaVersion != plugin.PackageVerifySchemaVersion {
		t.Fatalf("result schemaVersion=%q", verification.SchemaVersion)
	}

	// A refused package is a completed observation: exit 0, ok true, verified
	// false. Turning it into a process failure would hide the findings from a
	// caller that reads the envelope.
	stdout, _ = run(0, "plugin-package-verify", "-package", packagePath,
		"-expected-artifact-digest", "sha256:"+strings.Repeat("c", 64))
	envelope = decode(stdout)
	if !envelope.OK {
		t.Fatalf("a refusal must still be an observation: %+v", envelope)
	}
	resultJSON, err = json.Marshal(envelope.Result)
	if err != nil {
		t.Fatalf("re-encode result: %v", err)
	}
	if err := json.Unmarshal(resultJSON, &verification); err != nil {
		t.Fatalf("result is not a package verification: %v", err)
	}
	if verification.Verified {
		t.Fatal("a mismatched digest must not verify")
	}
	if len(verification.Checked) != 1 || verification.Checked[0] != "artifactDigest" {
		t.Fatalf("checked = %v, want only the supplied expectation", verification.Checked)
	}

	// Argument failures keep the INVALID_ARGUMENT code and exit 2.
	stdout, stderr = run(2, "plugin-package-verify")
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-verify", "-package", packagePath, "extra")
	envelope = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}
	// A missing file is a load failure, distinct from a package that was read
	// and refused.
	stdout, _ = run(2, "plugin-package-verify", "-package", filepath.Join(t.TempDir(), "absent.json"))
	envelope = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("missing package file: %+v", envelope)
	}

	// `tei commands` advertises the command with the same schemaVersion and the
	// flags this test just exercised.
	stdout, _ = run(0, "commands")
	var discovery struct {
		Commands []cliCommandRecord `json:"commands"`
	}
	if err := json.Unmarshal(stdout, &discovery); err != nil {
		t.Fatalf("commands JSON: %v", err)
	}
	found := false
	for _, record := range discovery.Commands {
		if record.Name != "plugin-package-verify" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-package-verify/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		if record.JSONContract != "enveloped" {
			t.Fatalf("advertised contract=%q", record.JSONContract)
		}
		want := map[string]bool{"package": true, "expected-build-plan-fingerprint": true, "expected-definition-fingerprint": true, "expected-artifact-digest": true}
		for _, name := range append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...) {
			delete(want, name)
		}
		if len(want) != 0 {
			t.Fatalf("advertised flags are missing %v (required=%v optional=%v)", want, record.RequiredFlags, record.OptionalFlags)
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-package-verify")
	}
}

func cidOf(t *testing.T, id string) core.CanonicalID {
	t.Helper()
	return core.MustCanonicalID(id)
}
