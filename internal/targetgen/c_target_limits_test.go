package targetgen_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// cLimitsWorkspaceFixture copies the checked-in C fixture that declares a
// limit in its manifest. The many-to-many Relation there states
// `overlapMaxRows: 16`, which is the value the bundle must carry.
func cLimitsWorkspaceFixture(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	source := filepath.Join(repoRoot, "internal", "codegen", "workspaceinput", "testdata", "c", "overlap")
	root := t.TempDir()
	destination := filepath.Join(root, "workspace")
	if err := os.CopyFS(destination, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	return destination
}

// TestGenerateCCarriesTheManifestLimitIntoTheBundle pins the whole path, not
// just its middle: the manifest's `limits:` section is read by Load, handed to
// the emitter as cemit.Input's limit, and printed into the generated header.
//
// The units of that path have their own tests — PrepareC's limits
// (TestPrepareCCarriesTheDeclaredRowLimitIntoTheBundle) and the emitter's
// `#define`. Nothing checked the product surface's end of it: GenerateC calls
// PrepareC itself, so a change that assembled the input in its own code
// instead would drop the limit while both unit tests still passed. A
// Workspace whose author declared `overlapMaxRows: 16` would then get a
// bundle with the default, and the memory bound it asked for would be gone.
func TestGenerateCCarriesTheManifestLimitIntoTheBundle(t *testing.T) {
	root := cLimitsWorkspaceFixture(t)
	app, err := targetgen.GenerateC(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("GenerateC: %v", err)
	}

	var header string
	for _, file := range app.Files {
		if strings.HasSuffix(file.Path, ".h") {
			header = string(file.Content)
		}
	}
	if header == "" {
		t.Fatalf("the bundle has no header: %+v", app.Files)
	}
	if !strings.Contains(header, "#define TEI_OVERLAP_MAX_ROWS 16") {
		t.Fatalf("the bundle does not carry the manifest's row limit:\n%s", header)
	}
}
