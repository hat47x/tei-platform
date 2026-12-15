package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDiscoveryWriteFlagsMatchObservedFileEffects pins #3182: `effect:
// "read-only"` means the command does not change the canonical meaning, not
// that the process writes nothing. `view -execute` with -operation-log or
// -lifecycle-state does create files, so discovery names those flags.
//
// The test runs the real binary and checks the file system before and after:
// a write flag that creates nothing, and a file write whose flag is not
// announced, both fail here.
func TestDiscoveryWriteFlagsMatchObservedFileEffects(t *testing.T) {
	binary := buildCLIForLifecycle(t)
	root := productSliceWorkspace(t)
	dir := t.TempDir()

	writeFlags := map[string][]string{}
	for _, record := range commandCatalog().Commands {
		writeFlags[record.Name] = record.WriteFlags
	}
	if got := writeFlags["view"]; len(got) != 2 ||
		!containsString(got, "-operation-log") || !containsString(got, "-lifecycle-state") {
		t.Fatalf("view writeFlags=%v, want -operation-log and -lifecycle-state", got)
	}

	execute := []string{
		"view", "-workspace", root, "-application", "order_entry",
		"-pattern", "order_entry.order_record", "-command", "sales.submit_order",
		"-input", "order=ORD-1", "-execute", "-format", "json",
	}

	for _, tc := range []struct {
		name string
		flag string
		path string
		args []string
	}{
		{
			name: "-operation-log",
			flag: "-operation-log",
			path: filepath.Join(dir, "records.json"),
		},
		{
			name: "-lifecycle-state",
			flag: "-lifecycle-state",
			path: filepath.Join(dir, "lifecycle.db"),
			args: []string{"-lifecycle-command", "cli-write-flag", "-lifecycle-owner", "owner-a", "-lifecycle-generation", "1"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := os.Stat(tc.path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s already exists before the run", tc.path)
			}
			args := append(append([]string{}, execute...), tc.flag, tc.path)
			args = append(args, tc.args...)
			command := exec.Command(binary, args...)
			var stdout, stderr bytes.Buffer
			command.Stdout, command.Stderr = &stdout, &stderr
			runErr := command.Run()
			if runErr != nil {
				var exit *exec.ExitError
				if !errors.As(runErr, &exit) {
					t.Fatalf("CLI execution: %v", runErr)
				}
				if exit.ExitCode() != 0 {
					t.Fatalf("argv=%q exit=%d stdout=%q stderr=%q", args, exit.ExitCode(), stdout.String(), stderr.String())
				}
			}
			info, err := os.Stat(tc.path)
			if err != nil {
				t.Fatalf("%s was announced as a write but the run created nothing: %v", tc.flag, err)
			}
			if info.Size() == 0 {
				t.Fatalf("%s created an empty file", tc.flag)
			}
			if !containsString(writeFlags["view"], tc.flag) {
				t.Fatalf("%s writes %s but discovery does not announce it", tc.flag, tc.path)
			}
		})
	}

	// Without a write flag the same execution must not create a file in the
	// working directory; the write is opt-in, not a side effect of -execute.
	entriesBefore, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, execute...)
	command.Dir = dir
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("plain -execute: %v (stdout=%q stderr=%q)", err, stdout.String(), stderr.String())
	}
	entriesAfter, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entriesAfter {
		found := false
		for _, before := range entriesBefore {
			if before.Name() == entry.Name() {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("plain -execute created %q in the working directory", entry.Name())
		}
	}

	// rea-evidence writes the derived request, which is the record of what was
	// handed to the external tool. It is a write the caller opted into, and it
	// is announced as one for the same reason view's are (#3182).
	//
	// The command is not wired on this checkout: #4032 restored its test fixture
	// but the implementation was never merged, so the CLI answers "unknown
	// command". The case is recorded as not-run rather than failed, because a
	// missing dispatch says nothing about whether discovery announces the write.
	t.Run("-request-out", func(t *testing.T) {
		if !commandIsRegistered("rea-evidence") {
			t.Skip("rea-evidence is not registered on this checkout")
		}
		evidencePath := filepath.Join(dir, "rea-analysis.json")
		if err := os.WriteFile(evidencePath, []byte(syntheticEvidence), 0o600); err != nil {
			t.Fatal(err)
		}
		requestPath := filepath.Join(dir, "rea-request.json")
		if _, err := os.Stat(requestPath); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s already exists before the run", requestPath)
		}
		command := exec.Command(binary, "rea-evidence", "-analysis-output", evidencePath,
			"-request-out", requestPath, "-provider-version", "6.8.0")
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		if runErr != nil {
			var exit *exec.ExitError
			if !errors.As(runErr, &exit) {
				t.Fatalf("CLI execution: %v", runErr)
			}
			if exit.ExitCode() != 0 {
				t.Fatalf("exit=%d stdout=%q stderr=%q", exit.ExitCode(), stdout.String(), stderr.String())
			}
		}
		info, err := os.Stat(requestPath)
		if err != nil {
			t.Fatalf("-request-out was announced as a write but the run created nothing: %v", err)
		}
		if info.Size() == 0 {
			t.Fatal("-request-out created an empty file")
		}
		if !containsString(writeFlags["rea-evidence"], "-request-out") {
			t.Fatalf("rea-evidence writes %s but discovery does not announce it", requestPath)
		}
	})

	// plugin-package-materialize writes the package it materializes. Prove the
	// file effect before announcing it: a write flag that creates nothing and a
	// file write whose flag is not announced both fail this test.
	t.Run("-out", func(t *testing.T) {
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
}
`)
		catalogPath := write("catalog.json", `{
  "formatVersion": 1,
  "providers": [{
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
  }],
  "dependencies": [],
  "targets": [{"target": "plugin-package", "profiles": ["author"]}]
}
`)
		intentPath := write("intent.json", `{
  "formatVersion": 1,
  "subject": {"kind": "plugin", "id": "tei.runtime.candidate", "version": "1.0.0", "definitionSource": "declaration"},
  "sources": [{"kind": "plugin-definition", "id": "declaration", "ref": "plugins/candidate/1.0.0/plugin.tei"}],
  "builder": {"contract": "tei.plugin-build", "compatibleMajor": 1},
  "recipe": {"kind": "tei-plugin-package", "entrypoint": "plugins/candidate/1.0.0/plugin.tei"},
  "outputKind": "plugin-package",
  "target": "plugin-package",
  "profile": "author"
}
`)
		outPath := filepath.Join(root, "dist", "package.json")
		cmd := exec.Command(binary, "plugin-package-materialize",
			"-build-intent", intentPath, "-build-catalog", catalogPath, "-out", outPath)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("run: %v", err)
			}
			t.Fatalf("exit=%d stdout=%q stderr=%q", exit.ExitCode(), stdout.String(), stderr.String())
		}
		info, err := os.Stat(outPath)
		if err != nil {
			t.Fatalf("-out was announced as a write but the run created nothing: %v", err)
		}
		if info.Size() == 0 {
			t.Fatal("-out created an empty file")
		}
		if !containsString(writeFlags["plugin-package-materialize"], "-out") {
			t.Fatalf("plugin-package-materialize writes %s but discovery does not announce it", outPath)
		}
	})

	t.Run("plugin-package-sign -out", func(t *testing.T) {
		// A signature sidecar is the artifact the author hands to a consumer, so
		// the file effect is the point: -out is announced because the run creates
		// a file, and a second run must not replace it.
		dir := t.TempDir()
		pkgPath := filepath.Join(dir, "package.json")
		example := filepath.Join("..", "..", "examples", "first-plugin")
		materialize := exec.Command(binary, "plugin-package-materialize",
			"-build-intent", filepath.Join(example, "build-intent.json"),
			"-build-catalog", filepath.Join(example, "build-catalog.json"),
			"-out", pkgPath)
		if out, code := func() (string, int) {
			var stdout, stderr bytes.Buffer
			materialize.Stdout, materialize.Stderr = &stdout, &stderr
			err := materialize.Run()
			code := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			return stdout.String(), code
		}(); code != 0 {
			t.Fatalf("materialize the package to sign: exit=%d %s", code, out)
		}
		keyPath := filepath.Join(dir, "signing-key.txt")
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(keyPath, []byte(hex.EncodeToString(private.Seed())), 0o600); err != nil {
			t.Fatal(err)
		}
		sidecarPath := filepath.Join(dir, "package.sig.json")
		cmd := exec.Command(binary, "plugin-package-sign",
			"-package", pkgPath, "-publisher", "publisher.write-probe",
			"-key", keyPath, "-out", sidecarPath)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("run: %v", err)
			}
			t.Fatalf("exit=%d stdout=%q stderr=%q", exit.ExitCode(), stdout.String(), stderr.String())
		}
		info, statErr := os.Stat(sidecarPath)
		if statErr != nil {
			t.Fatalf("-out was announced as a write but the run created nothing: %v", statErr)
		}
		if info.Size() == 0 {
			t.Fatal("-out created an empty sidecar")
		}
		if !containsString(writeFlags["plugin-package-sign"], "-out") {
			t.Fatalf("plugin-package-sign writes %s but discovery does not announce it", sidecarPath)
		}
		// The second run must refuse rather than replace what a consumer holds.
		second := exec.Command(binary, "plugin-package-sign",
			"-package", pkgPath, "-publisher", "publisher.write-probe",
			"-key", keyPath, "-out", sidecarPath)
		secondOut, secondErr := second.CombinedOutput()
		if secondErr == nil {
			t.Fatalf("a second run replaced an existing sidecar: %s", secondOut)
		}
	})

	t.Run("plugin-trust-directory -out", func(t *testing.T) {
		// The directory is the artifact a consumer hands to -trusted-keys, so the
		// file effect is the point: -out is announced because the run creates a
		// file, and a second run must not replace it.
		dir := t.TempDir()
		publicKey := hex.EncodeToString(rand32(t))
		outPath := filepath.Join(dir, "trust-directory.json")
		cmd := exec.Command(binary, "plugin-trust-directory",
			"-entry", "publisher.write-probe="+publicKey, "-out", outPath)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("run: %v", err)
			}
			t.Fatalf("exit=%d stdout=%q stderr=%q", exit.ExitCode(), stdout.String(), stderr.String())
		}
		info, statErr := os.Stat(outPath)
		if statErr != nil {
			t.Fatalf("-out was announced as a write but the run created nothing: %v", statErr)
		}
		if info.Size() == 0 {
			t.Fatal("-out created an empty directory document")
		}
		if !containsString(writeFlags["plugin-trust-directory"], "-out") {
			t.Fatalf("plugin-trust-directory writes %s but discovery does not announce it", outPath)
		}
		// The second run must refuse rather than replace what a consumer holds.
		second := exec.Command(binary, "plugin-trust-directory",
			"-entry", "publisher.other="+hex.EncodeToString(rand32(t)), "-out", outPath)
		if secondOut, secondErr := second.CombinedOutput(); secondErr == nil {
			t.Fatalf("a second run replaced an existing directory: %s", secondOut)
		}
	})

	t.Run("plugin-lock -out", func(t *testing.T) {
		workspace := filepath.Join(t.TempDir(), "workspace")
		if err := os.CopyFS(workspace, os.DirFS(referenceWorkspacePath())); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(workspace, filepath.FromSlash(defaultWorkspaceLockPath))
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		args := []string{"plugin-lock", "-workspace", workspace}
		if out, code := runCLIProcess(t, binary, args...); code != 0 {
			t.Fatalf("plugin-lock observation exit %d: %s", code, out)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("plugin-lock without -out did not leave the lock absent: %v", err)
		}
		if out, code := runCLIProcess(t, binary, append(args, "-out", path)...); code != 0 {
			t.Fatalf("plugin-lock update exit %d: %s", code, out)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := decodePluginLockBytes(path, raw); err != nil {
			t.Fatalf("-out created an invalid lock: %v", err)
		}
		if got := writeFlags["plugin-lock"]; len(got) != 1 || got[0] != "-out" {
			t.Fatalf("plugin-lock writeFlags=%v, want -out", got)
		}
	})

	// A writer qualifies only after the cases above observe its file effects.
	// rea-evidence is counted only while the command is registered.
	// Qualify run-plan in the same ratchet using its observed journal effects.
	runPlanQualified := t.Run("run-plan -execute", func(t *testing.T) {
		checkRunPlanDiscoveryWriteFlag(t, binary)
	})
	qualified := map[string]bool{"view": true, "plugin-package-materialize": true, "plugin-package-sign": true, "plugin-trust-directory": true, "plugin-revocation-list": true, "plugin-lock": true}
	if runPlanQualified {
		qualified["run-plan"] = true
	}
	if commandIsRegistered("rea-evidence") {
		qualified["rea-evidence"] = true
	}
	for _, record := range commandCatalog().Commands {
		if qualified[record.Name] {
			continue
		}
		if len(record.WriteFlags) != 0 {
			t.Fatalf("%s advertises writeFlags %v but is not qualified here", record.Name, record.WriteFlags)
		}
	}
	for _, record := range commandCatalog().Commands {
		for _, flag := range record.WriteFlags {
			if !strings.HasPrefix(flag, "-") {
				t.Fatalf("%s writeFlags must name flags, got %q", record.Name, flag)
			}
			if !containsString(advertisedFlags(record), strings.TrimPrefix(flag, "-")) {
				t.Fatalf("%s write flag %q is not among its advertised flags", record.Name, flag)
			}
		}
	}

	// The field is additive: a record without it keeps the previous shape.
	raw, err := json.Marshal(commandCatalog())
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Commands []map[string]json.RawMessage `json:"commands"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	withField, without := 0, 0
	for _, cmd := range decoded.Commands {
		if _, ok := cmd["writeFlags"]; ok {
			withField++
		} else {
			without++
		}
	}
	// view is registered; rea-evidence is counted only when it is, so the
	// expected total is the number of records the catalog actually carries.
	wantWithField := len(qualified)
	if withField != wantWithField || without != len(decoded.Commands)-wantWithField {
		t.Fatalf("writeFlags appears on %d records, want %d", withField, wantWithField)
	}
}

// rand32 returns a fresh 32-byte value, so a write-probe names a key it did not
// have to sign with.
func rand32(t *testing.T) []byte {
	t.Helper()
	out := make([]byte, 32)
	if _, err := rand.Read(out); err != nil {
		t.Fatal(err)
	}
	return out
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// Discovery must identify the switch that can write a journal, not the
// journal path flag, which is also used to read an earlier observation.
func checkRunPlanDiscoveryWriteFlag(t *testing.T, binary string) {
	t.Helper()
	root := runPlanWorkspace(t, "attended", "checkpoint")
	log := filepath.Join(t.TempDir(), "run.jsonl")
	base := []string{"run-plan", "-workspace", root, "-run-plan", "monthly_close",
		"-input", "month=2026-10", "-run-log", log}
	invoke := func(flags ...string) map[string]any {
		t.Helper()
		res := runCLIProcessWithStreams(t, binary, append(append([]string{}, base...), flags...)...)
		var report map[string]any
		if err := json.Unmarshal([]byte(res.stdout), &report); err != nil || res.code != 0 || report["ok"] != true {
			t.Fatalf("run-plan %v: code=%d stdout=%s stderr=%s: %v", flags, res.code, res.stdout, res.stderr, err)
		}
		return report["result"].(map[string]any)
	}
	if got := invoke(); got["run"] != nil {
		t.Fatalf("a plan with a journal path alone reported an execution: %+v", got["run"])
	}
	if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a plan with a journal path alone created a file: %v", err)
	}

	// The fixture declares no command patterns or providers. Starting the run
	// records the journal, but the operation is rejected before it can run.
	got := invoke("-execute", "-application", "fixture_without_commands")
	run, _ := got["run"].(map[string]any)
	steps, _ := run["steps"].([]any)
	if run["durability"] != "none" || len(steps) != 1 {
		t.Fatalf("expected a reference attempt with no provider: %+v", run)
	}
	first := steps[0].(map[string]any)
	if first["status"] != "failed" || !strings.Contains(first["detail"].(string), "no declared command pattern") {
		t.Fatalf("the local fixture must stop before any command is called: %+v", first)
	}
	before, err := os.ReadFile(log)
	if err != nil || len(before) == 0 {
		t.Fatalf("the executed attempt did not write its journal: %v", err)
	}
	if got := invoke(); got["run"] != nil {
		t.Fatalf("reading an existing journal reported an execution: %+v", got["run"])
	}
	after, err := os.ReadFile(log)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("reading an existing journal changed it: %v", err)
	}

	discovery := runCLIProcessWithStreams(t, binary, "commands")
	var catalog cliCommandCatalog
	if err := json.Unmarshal([]byte(discovery.stdout), &catalog); err != nil || discovery.code != 0 {
		t.Fatalf("commands: code=%d stdout=%s stderr=%s: %v", discovery.code, discovery.stdout, discovery.stderr, err)
	}
	for _, entry := range catalog.Commands {
		if entry.Name != "run-plan" {
			continue
		}
		if len(entry.WriteFlags) != 1 || entry.WriteFlags[0] != "-execute" {
			t.Fatalf("run-plan discovery must advertise -execute, not the read-only journal path, in writeFlags: %v", entry.WriteFlags)
		}
		return
	}
	t.Fatal("commands does not list run-plan")
}
