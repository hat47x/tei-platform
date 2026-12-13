package studiohost

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/cliops"
)

// TestStudioSurfaceAgreesWithTheCommandCatalogue runs the real CLI command
// catalogue and checks the Studio read-only surface against it. The document is
// decoded with internal/cliops, the same consumer path `-command-catalog` uses
// at startup.
func TestStudioSurfaceAgreesWithTheCommandCatalogue(t *testing.T) {
	catalog := realCommandCatalog(t)
	if err := VerifyCommandCatalog(catalog); err != nil {
		t.Fatalf("Studio surface disagrees with the catalogue: %v", err)
	}
}

// TestStudioSurfaceDriftIsDetected is the negative control: a catalogue that
// no longer advertises one of the mirrored commands must be refused.
func TestStudioSurfaceDriftIsDetected(t *testing.T) {
	catalog := realCommandCatalog(t)
	kept := catalog.Commands[:0]
	for _, command := range catalog.Commands {
		if command.Name == "inspect" {
			command.Advertised = false
			kept = append(kept, command)
			continue
		}
		kept = append(kept, command)
	}
	catalog.Commands = kept
	err := VerifyCommandCatalog(catalog)
	if err == nil {
		t.Fatal("a catalogue without an advertised inspect was accepted")
	}
	if !strings.Contains(err.Error(), "inspect") {
		t.Fatalf("drift diagnostic does not name the command: %v", err)
	}
}

func realCommandCatalog(t *testing.T) cliops.Catalog {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", path, "../../cmd/tei").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(path, "command-catalog")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("command-catalog: %v (%s)", err, stderr.String())
	}
	catalog, err := cliops.Decode(stdout.Bytes())
	if err != nil {
		t.Fatalf("decode command-catalog: %v", err)
	}
	return catalog
}
