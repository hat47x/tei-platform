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

	"tei/internal/cliops"
)

// TestToolInputSchemasAgreeWithTheCommandCatalogue runs the real CLI command
// catalogue and the adapter's production verification against it, so the
// hand-written tool definitions and the shared command system cannot drift
// (#1158, ADR-0048 §2.6). The document is decoded with internal/cliops, the
// same consumer path a Studio host or DSL Shell uses.
func TestToolInputSchemasAgreeWithTheCommandCatalogue(t *testing.T) {
	cliPath := buildCommandCatalogCLI(t)
	stdout, stderr, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr)
	}
	catalog, err := cliops.Decode([]byte(stdout))
	if err != nil {
		t.Fatalf("command-catalog is not the shared document: %v\n%s", err, stdout)
	}
	if catalog.SchemaVersion != cliops.CatalogSchemaVersion {
		t.Fatalf("command-catalog schemaVersion = %q", catalog.SchemaVersion)
	}
	if err := verifyToolsAgainstCatalog(toolList(), catalog); err != nil {
		t.Fatalf("tool schemas disagree with the catalogue: %v", err)
	}
}

// TestToolSchemaDriftIsDetected is the negative control: the same verification
// must refuse a catalogue that no longer declares one of the tool's required
// inputs, so the positive test cannot pass vacuously.
func TestToolSchemaDriftIsDetected(t *testing.T) {
	cliPath := buildCommandCatalogCLI(t)
	stdout, _, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v", err)
	}
	catalog, err := cliops.Decode([]byte(stdout))
	if err != nil {
		t.Fatal(err)
	}
	dropped := false
	for index := range catalog.Commands {
		if catalog.Commands[index].Name != "trace" {
			continue
		}
		required := catalog.Commands[index].RequiredFlags[:0]
		for _, flag := range catalog.Commands[index].RequiredFlags {
			if flag == "scope" {
				dropped = true
				continue
			}
			required = append(required, flag)
		}
		catalog.Commands[index].RequiredFlags = required
	}
	if !dropped {
		t.Fatal("trace no longer declares -scope; the fixture predates the tool")
	}
	if err := verifyToolsAgainstCatalog(toolList(), catalog); err == nil {
		t.Fatal("the verification accepted a catalogue missing trace's -scope")
	} else if !strings.Contains(err.Error(), "-scope") {
		t.Fatalf("drift diagnostic does not name the flag: %v", err)
	}
}

// TestAdapterRefusesADisagreeingCommandCatalog runs the adapter with the opt-in
// startup check and a mutated catalogue: a disagreement stops startup with exit
// 2 and a diagnostic, instead of running two entrances with different contracts.
func TestAdapterRefusesADisagreeingCommandCatalog(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cliPath := filepath.Join(dir, "tei")
	adapterPath := filepath.Join(dir, "tei-mcp")
	if runtime.GOOS == "windows" {
		cliPath += ".exe"
		adapterPath += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", cliPath, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	if out, err := exec.Command("go", "build", "-o", adapterPath, ".").CombinedOutput(); err != nil {
		t.Fatalf("build adapter: %v\n%s", err, out)
	}
	catalogPath := filepath.Join(dir, "command-catalog.json")
	stdout, stderr, err := runCLI(t, cliPath, "command-catalog")
	if err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr)
	}
	if err := os.WriteFile(catalogPath, []byte(stdout), 0o600); err != nil {
		t.Fatal(err)
	}

	runAdapter := func(path string) (string, int) {
		t.Helper()
		cmd := exec.Command(adapterPath, "-workspace", root, "-command-catalog", path)
		cmd.Stdin = bytes.NewReader(nil)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("adapter: %v", err)
			}
			code = exit.ExitCode()
		}
		return stderr.String(), code
	}
	if stderr, code := runAdapter(catalogPath); code != 0 {
		t.Fatalf("adapter with the current catalogue exit=%d stderr=%q", code, stderr)
	}

	var catalog cliops.Catalog
	if err := json.Unmarshal([]byte(stdout), &catalog); err != nil {
		t.Fatal(err)
	}
	for index := range catalog.Commands {
		if catalog.Commands[index].Name == "trace" {
			catalog.Commands[index].RequiredFlags = nil
		}
	}
	mutated, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	mutatedPath := filepath.Join(dir, "command-catalog-drift.json")
	if err := os.WriteFile(mutatedPath, mutated, 0o600); err != nil {
		t.Fatal(err)
	}
	stderr, code := runAdapter(mutatedPath)
	if code != 2 || !strings.Contains(stderr, "command-catalog disagrees") {
		t.Fatalf("adapter with a drifted catalogue exit=%d stderr=%q", code, stderr)
	}
	// A missing document is refused too, not silently ignored.
	stderr, code = runAdapter(filepath.Join(dir, "missing.json"))
	if code != 2 || !strings.Contains(stderr, "command-catalog disagrees") {
		t.Fatalf("adapter with a missing catalogue exit=%d stderr=%q", code, stderr)
	}
}

func buildCommandCatalogCLI(t *testing.T) string {
	t.Helper()
	cliPath := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cliPath += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", cliPath, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	return cliPath
}

func runCLI(t *testing.T, cliPath string, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(cliPath, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}
