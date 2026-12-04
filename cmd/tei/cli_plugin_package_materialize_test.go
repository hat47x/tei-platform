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

	"tei/internal/buildintent"
	"tei/internal/plugin"
)

// TestPluginPackageMaterializeCLI pins the author-side boundary: the author names
// a build intent and a catalog, the command derives the plan through the existing
// resolver, writes canonical SB-1 bytes, and then **re-reads the file it wrote**
// to verify it.
//
// The round trip is the point of this test. It does not stop at "the command
// exited 0": it takes the bytes the command wrote, hands them to the
// consumer-side `plugin-package-verify`, and requires the consumer to see the
// same fingerprints the producer reported. A producer that only checked its own
// in-memory value would pass a weaker test and still ship bytes that do not
// re-read.
func TestPluginPackageMaterializeCLI(t *testing.T) {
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

	// The author's own tree: one plugin declaration, one build catalog, one build
	// intent. The source root is the catalog's directory, so the locator below is
	// relative to it.
	root := t.TempDir()
	write := func(relative, content string) string {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("plugins/candidate/1.0.0/plugin.tei", `plugin tei.runtime.candidate v1.0.0 {
    runtime builtin

    provides observation-provider runtime.candidate.observer {
    }
}
`)
	// The catalog offers exactly one builder for the plugin-package recipe and one
	// target profile, so provider selection is unambiguous.
	catalogPath := write("catalog.json", `{
  "formatVersion": 1,
  "providers": [
    {
      "plugin": "tei.builder.package.author",
      "version": "1.0.0",
      "implementation": "package",
      "contract": "tei.plugin-build",
      "contractMajor": 1,
      "authorityScope": "build-tool",
      "artifactDigest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
      "recipeKinds": ["tei-plugin-package"],
      "targets": ["plugin-package"],
      "profiles": ["author"]
    }
  ],
  "dependencies": [],
  "targets": [
    {"target": "plugin-package", "profiles": ["author"]}
  ]
}
`)
	intentPath := write("intent.json", `{
  "formatVersion": 1,
  "subject": {
    "kind": "plugin",
    "id": "tei.runtime.candidate",
    "version": "1.0.0",
    "definitionSource": "declaration"
  },
  "sources": [
    {"kind": "plugin-definition", "id": "declaration", "ref": "plugins/candidate/1.0.0/plugin.tei"}
  ],
  "builder": {"contract": "tei.plugin-build", "compatibleMajor": 1},
  "recipe": {"kind": "tei-plugin-package", "entrypoint": "plugins/candidate/1.0.0/plugin.tei"},
  "outputKind": "plugin-package",
  "target": "plugin-package",
  "profile": "author"
}
`)
	outPath := filepath.Join(root, "dist", "candidate-1.0.0.json")

	decode := func(raw []byte) (cliResultEnvelope, pluginPackageMaterializeReport) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-package-materialize/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report pluginPackageMaterializeReport
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a materialize report: %v", err)
			}
		}
		return envelope, report
	}

	// Materialize and verify in one run.
	stdout, stderr := run(0, "plugin-package-materialize",
		"-build-intent", intentPath, "-build-catalog", catalogPath, "-out", outPath)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if !report.Written {
		t.Fatal("the default run must write the file")
	}
	if !report.Verification.Verified {
		t.Fatalf("the command's own re-read refused the bytes: %+v", report.Verification.Findings)
	}
	if report.BytesDigest == "" || report.PlanFingerprint == "" || report.DefinitionFingerprint == "" {
		t.Fatalf("the report must name what it produced: %+v", report)
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("the report must name what it does not claim")
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("the file was reported written but is not on disk: %v", err)
	}

	// The consumer side must see the same bytes. This is the round trip: the
	// producer's claim is checked by a different command reading the same file.
	consumerOut, _ := run(0, "plugin-package-verify", "-package", outPath,
		"-expected-build-plan-fingerprint", report.PlanFingerprint,
		"-expected-definition-fingerprint", report.DefinitionFingerprint,
		"-expected-artifact-digest", report.BytesDigest)
	var consumerEnvelope cliResultEnvelope
	if err := json.Unmarshal(consumerOut, &consumerEnvelope); err != nil {
		t.Fatalf("consumer did not return JSON: %v", err)
	}
	var consumer plugin.PackageVerification
	payload, err := json.Marshal(consumerEnvelope.Result)
	if err != nil {
		t.Fatalf("re-encode consumer result: %v", err)
	}
	if err := json.Unmarshal(payload, &consumer); err != nil {
		t.Fatalf("consumer result is not a verification: %v", err)
	}
	if !consumer.Verified {
		t.Fatalf("the consumer refused the produced bytes: %+v", consumer.Findings)
	}
	if consumer.BytesDigest != report.BytesDigest {
		t.Fatalf("producer said %s, consumer measured %s", report.BytesDigest, consumer.BytesDigest)
	}
	if consumer.DefinitionFingerprint != report.DefinitionFingerprint {
		t.Fatalf("producer said %s, consumer measured %s",
			report.DefinitionFingerprint, consumer.DefinitionFingerprint)
	}

	// The plan the report carries is the plan the intent resolves to, so a reader
	// can replay it without this command.
	intentRaw, err := os.ReadFile(intentPath)
	if err != nil {
		t.Fatal(err)
	}
	catalogRaw, err := os.ReadFile(catalogPath)
	if err != nil {
		t.Fatal(err)
	}
	intent, err := buildintent.ParseIntent(intentRaw)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := buildintent.ParseBuildCatalog(catalogRaw)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := buildintent.Resolve(intent, buildintent.NewBuildContext(filepath.Dir(catalogPath), catalog))
	if err != nil {
		t.Fatalf("the intent must resolve independently: %v", err)
	}
	if report.PlanFingerprint != receipt.PlanFingerprint {
		t.Fatalf("the command's plan %s is not the resolver's %s",
			report.PlanFingerprint, receipt.PlanFingerprint)
	}

	// A second run refuses to clobber the file: a package is a distributable
	// artifact, so replacing one changes what a consumer's recorded digest means.
	run(2, "plugin-package-materialize",
		"-build-intent", intentPath, "-build-catalog", catalogPath, "-out", outPath)

	// A dry run does not write, and still verifies what it would have written.
	dryPath := filepath.Join(root, "dist", "dry-run.json")
	stdout, _ = run(0, "plugin-package-materialize",
		"-build-intent", intentPath, "-build-catalog", catalogPath, "-out", dryPath, "-write=false")
	_, dry := decode(stdout)
	if dry.Written {
		t.Fatal("a dry run must not write")
	}
	if !dry.Verification.Verified {
		t.Fatalf("a dry run must still verify its bytes: %+v", dry.Verification.Findings)
	}
	if _, err := os.Stat(dryPath); err == nil {
		t.Fatal("a dry run created the file")
	}
	// The dry run's bytes are the same bytes, so the same fingerprints.
	if dry.BytesDigest != report.BytesDigest || dry.PlanFingerprint != report.PlanFingerprint {
		t.Fatalf("a dry run produced different bytes: %+v vs %+v", dry, report)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-package-materialize")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing arguments: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-package-materialize",
		"-build-intent", intentPath, "-build-catalog", catalogPath, "-out", outPath, "extra")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}
	// A catalog that cannot be read is a load failure, distinct from an intent
	// the resolver refuses.
	stdout, _ = run(2, "plugin-package-materialize",
		"-build-intent", intentPath, "-build-catalog", filepath.Join(root, "absent.json"), "-out", outPath)
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("missing catalog: %+v", envelope)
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
		if record.Name != "plugin-package-materialize" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-package-materialize/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{
			"build-intent": true, "build-catalog": true, "out": true, "write": true,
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
		t.Fatal("tei commands does not advertise plugin-package-materialize")
	}
	_ = strings.TrimSpace
}
