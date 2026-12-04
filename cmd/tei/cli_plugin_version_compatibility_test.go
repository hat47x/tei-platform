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

// TestPluginVersionCompatibilityCLI pins the CLI boundary of
// `plugin-version-compatibility`: the envelope, one row per axis, and the rule
// that an axis the package format does not carry is named as not-compared rather
// than reported as compatible.
func TestPluginVersionCompatibilityCLI(t *testing.T) {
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

	// A real canonical package, materialized through the product path so this
	// command reads bytes that a producer could actually ship.
	definition := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.compat"),
		Version: "1.2.3",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
	}
	plan := plugin.BuildPlan{
		FormatVersion:               plugin.BuildPlanFormatVersion,
		Plugin:                      plugin.Identity{ID: definition.ID, Version: definition.Version},
		PluginDefinitionFingerprint: plugin.BuildDefinitionFingerprint(definition),
		Sources: []plugin.BuildSource{{
			Kind:    "plugin-definition",
			ID:      "source",
			Locator: "plugins/compat/1.2.3/plugin.tei",
			Digest:  "sha256:" + strings.Repeat("a", 64),
		}},
		Builder: plugin.BuilderIdentity{
			ID:              core.MustCanonicalID("tei.builder.package.seed"),
			Version:         "1.0.0",
			ContractVersion: "tei.plugin-build/v1",
			ArtifactDigest:  "sha256:" + strings.Repeat("b", 64),
		},
		Recipe:     plugin.BuildRecipe{Kind: "tei-plugin-package", Entrypoint: "plugins/compat/1.2.3/plugin.tei"},
		OutputKind: plugin.BuildOutputPluginPackage,
		Target:     "plugin-package",
	}
	raw, err := plugin.MaterializePluginPackage(definition, plan)
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	packagePath := filepath.Join(t.TempDir(), "package.json")
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	decode := func(raw []byte) (cliResultEnvelope, plugin.VersionCompatibility) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-version-compatibility/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report plugin.VersionCompatibility
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a version compatibility report: %v", err)
			}
		}
		return envelope, report
	}

	// A package this build wrote is compatible with this build.
	stdout, stderr := run(0, "plugin-version-compatibility", "-package", packagePath)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if !report.Compatible {
		t.Fatalf("a package this build wrote must be compatible: incompatible=%v unknown=%v",
			report.Incompatible, report.Unknown)
	}
	if len(report.Rows) != len(plugin.CompatibilityAxes) {
		t.Fatalf("rows=%d, want one per axis", len(report.Rows))
	}

	// The axes the SB-1 manifest does not carry are not-compared, not compatible.
	byAxis := map[string]plugin.CompatibilityRow{}
	for _, row := range report.Rows {
		byAxis[row.Axis] = row
	}
	for _, axis := range []string{plugin.AxisPackageFormat, plugin.AxisRuntimeKind} {
		row, ok := byAxis[axis]
		if !ok {
			t.Fatalf("missing axis %s", axis)
		}
		if row.Verdict != plugin.CompatibilityCompatible {
			t.Fatalf("axis %s verdict=%s", axis, row.Verdict)
		}
		if row.PackageSide == "" {
			t.Fatalf("axis %s must name the package side: %+v", axis, row)
		}
		// The runtime axis has no single host-side value: the host's answer is a
		// set of kinds, so the row names the package's kind and the rule states
		// membership. Only an axis with a single host value names both sides.
		if axis == plugin.AxisPackageFormat && row.HostSide == "" {
			t.Fatalf("axis %s must name the host side: %+v", axis, row)
		}
	}
	for _, axis := range []string{plugin.AxisBuilderContract, plugin.AxisBuildPlanFormat} {
		row, _ := byAxis[axis]
		if row.Verdict != plugin.CompatibilityNotApplicable {
			t.Fatalf("axis %s must be not-applicable, not %s", axis, row.Verdict)
		}
		if row.Message == "" {
			t.Fatalf("axis %s must say why it was not compared", axis)
		}
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}

	// A byte-level refusal leaves the axes unknown rather than compatible.
	brokenPath := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(brokenPath, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _ = run(0, "plugin-version-compatibility", "-package", brokenPath)
	envelope, broken := decode(stdout)
	if !envelope.OK {
		t.Fatalf("a refused package must stay ok: %+v", envelope)
	}
	if broken.Compatible {
		t.Fatal("refused bytes must not be reported as compatible")
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-version-compatibility")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -package: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-version-compatibility", "-package", packagePath, "extra")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-version-compatibility",
		"-package", filepath.Join(t.TempDir(), "absent.json"))
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INPUT_LOAD_FAILED" {
		t.Fatalf("missing package file: %+v", envelope)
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
		if record.Name != "plugin-version-compatibility" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-version-compatibility/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		all := append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...)
		if !containsString(all, "package") {
			t.Fatalf("advertised flags do not include -package: %v", all)
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-version-compatibility")
	}
}

// TestLoadFailureCodesDistinguishInputFromWorkspace pins #7053: a named input file
// that cannot be opened is INPUT_LOAD_FAILED, while a workspace that cannot be
// loaded stays WORKSPACE_LOAD_FAILED. The two ask a caller to look in different
// places, so one code for both makes a correct caller act on the wrong object.
func TestLoadFailureCodesDistinguishInputFromWorkspace(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	run := func(args ...string) (int, []byte) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err := cmd.Run()
		if err == nil {
			return 0, stdout.Bytes()
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("CLI execution: %v", err)
		}
		return exit.ExitCode(), stdout.Bytes()
	}
	codeOf := func(body []byte) string {
		t.Helper()
		var env struct {
			Error *struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &env); err != nil {
			t.Fatalf("envelope is not JSON: %v\n%s", err, body)
		}
		if env.Error == nil {
			t.Fatalf("expected an error envelope, got %s", body)
		}
		return env.Error.Code
	}

	// A named package file that does not exist: the caller passed a path.
	inputExit, inputBody := run("plugin-version-compatibility", "-package", filepath.Join(t.TempDir(), "absent.sb1"))
	if inputExit != 2 {
		t.Fatalf("missing -package exit=%d want 2 (body=%s)", inputExit, inputBody)
	}
	if got := codeOf(inputBody); got != "INPUT_LOAD_FAILED" {
		t.Fatalf("a missing -package must be INPUT_LOAD_FAILED, got %s", got)
	}

	// A workspace path that does not exist: the caller passed a workspace.
	wsExit, wsBody := run("model", "catalog", "-workspace", filepath.Join(t.TempDir(), "absent-workspace"))
	if wsExit != 2 {
		t.Fatalf("missing -workspace exit=%d want 2 (body=%s)", wsExit, wsBody)
	}
	if got := codeOf(wsBody); got != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("a missing -workspace must stay WORKSPACE_LOAD_FAILED, got %s", got)
	}
}
