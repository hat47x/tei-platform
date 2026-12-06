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

// TestPluginCandidateSetCLI pins the CLI boundary of `plugin-candidate-set`: the
// envelope, the per-requirement candidate list, the distinction between an
// id requirement (where the newest version wins) and a capability requirement
// (where several providers stay open), and the guarantee that nothing is chosen.
func TestPluginCandidateSetCLI(t *testing.T) {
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

	materializeWithRequires := func(requires []plugin.Requirement) []byte {
		definition := plugin.Definition{
			ID:       core.MustCanonicalID("tei.runtime.needs.candidates"),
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
				Locator: "plugins/needs-candidates/1.0.0/plugin.tei",
				Digest:  "sha256:" + strings.Repeat("a", 64),
			}},
			Builder: plugin.BuilderIdentity{
				ID:              core.MustCanonicalID("tei.builder.package.seed"),
				Version:         "1.0.0",
				ContractVersion: "tei.plugin-build/v1",
				ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
			},
			Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/needs-candidates/1.0.0/plugin.tei"},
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
	write("tei.workspace.yaml", "workspace: plugin_candidate_set\nformatVersion: 1\nsources:\n  - plugins\n")
	// Two vendors offer the same capability, so a capability requirement has two
	// candidates and stays open.
	write("plugins/provider-one/1.0.0/plugin.tei", `plugin tei.runtime.provider.one v1.0.0 {
    runtime builtin

    provides database-provider database.any {
        provider postgres
    }
}
`)
	write("plugins/provider-two/2.0.0/plugin.tei", `plugin tei.runtime.provider.two v2.0.0 {
    runtime builtin

    provides database-provider database.any {
        provider postgres
    }
}
`)

	decode := func(raw []byte) (cliResultEnvelope, plugin.CandidateSet) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-candidate-set/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report plugin.CandidateSet
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a candidate set: %v", err)
			}
		}
		return envelope, report
	}

	// The declared id requirement resolves to the one plugin that declares it.
	stdout, stderr := run(0, "plugin-candidate-set", "-package", packagePath, "-workspace", workspaceDir)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if len(report.Requirements) != 1 {
		t.Fatalf("requirements = %+v, want the one declared requirement", report.Requirements)
	}
	entry := report.Requirements[0]
	if entry.Plugin != "tei.runtime.provider.one" {
		t.Fatalf("requirement = %+v", entry)
	}
	if len(entry.Candidates) != 1 || entry.Candidates[0].Version != "1.0.0" {
		t.Fatalf("candidates = %+v", entry.Candidates)
	}
	if entry.Ambiguous || entry.Missing {
		t.Fatalf("the requirement is satisfied exactly once: %+v", entry)
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}

	// A capability requirement collects every provider and stays open.
	stdout, _ = run(0, "plugin-candidate-set", "-package", packagePath, "-workspace", workspaceDir,
		"-capability-kind", "database-provider", "-capability-id", "database.any")
	_, byCapability := decode(stdout)
	if len(byCapability.Requirements) != 2 {
		t.Fatalf("requirements = %+v, want the declared one plus the capability one", byCapability.Requirements)
	}
	var capabilityEntry *plugin.RequirementCandidates
	for i := range byCapability.Requirements {
		if byCapability.Requirements[i].Capability != "" {
			capabilityEntry = &byCapability.Requirements[i]
		}
	}
	if capabilityEntry == nil {
		t.Fatalf("the capability requirement is missing: %+v", byCapability.Requirements)
	}
	if len(capabilityEntry.Candidates) != 2 {
		t.Fatalf("candidates = %+v, want both providers", capabilityEntry.Candidates)
	}
	if !capabilityEntry.Ambiguous {
		t.Fatal("two providers must leave the choice open")
	}
	if len(byCapability.AmbiguousRequirements) != 1 {
		t.Fatalf("ambiguous requirements = %v", byCapability.AmbiguousRequirements)
	}

	// The two flags must come together.
	stdout, _ = run(2, "plugin-candidate-set", "-package", packagePath, "-workspace", workspaceDir,
		"-capability-kind", "database-provider")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("half a capability requirement: %+v", envelope)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-candidate-set")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-candidate-set", "-package", packagePath)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -workspace: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-candidate-set", "-package", packagePath, "-workspace", workspaceDir, "extra")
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
		if record.Name != "plugin-candidate-set" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-candidate-set/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		all := append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...)
		for _, want := range []string{"package", "workspace", "world", "capability-kind", "capability-id"} {
			if !containsString(all, want) {
				t.Fatalf("advertised flags missing %q: %v", want, all)
			}
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-candidate-set")
	}
}
