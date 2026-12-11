package appgen

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The package carried no tests, so the two functions below — the artifact
// digest every provenance record quotes, and the module file the generated tree
// builds from — were checked only by the full pipeline that calls them.

// TestFileDigestIsTheBareHashOfTheFileBytes pins the form of the digest.
//
// fileDigest returns the hex digest WITHOUT the "sha256:" prefix: the caller
// (buildModule) composes "sha256:" + digest. If fileDigest ever returned the
// prefixed form itself, the recorded digest would read "sha256:sha256:…" and a
// reader comparing it against another digest would see a mismatch that is not
// one. The expected value is computed here from the file bytes, not read back
// from the function.
func TestFileDigestIsTheBareHashOfTheFileBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact.exe")
	content := []byte("a small artifact standing in for the built Go binary\x00\x01\x02")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := fileDigest(path)
	if err != nil {
		t.Fatalf("fileDigest: %v", err)
	}
	sum := sha256.Sum256(content)
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("fileDigest = %q, want %q", got, want)
	}
	if strings.HasPrefix(got, "sha256:") {
		t.Fatalf("fileDigest = %q carries the prefix the caller adds", got)
	}
	if len(got) != 64 {
		t.Fatalf("fileDigest = %q has %d characters, want 64", got, len(got))
	}
}

// TestFileDigestChangesWithOneByte pins that the digest follows the bytes, so a
// modified artifact cannot keep the recorded digest.
func TestFileDigestChangesWithOneByte(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first")
	second := filepath.Join(dir, "second")
	if err := os.WriteFile(first, []byte("tei-artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("tei-artifacT"), 0o600); err != nil {
		t.Fatal(err)
	}
	one, err := fileDigest(first)
	if err != nil {
		t.Fatal(err)
	}
	two, err := fileDigest(second)
	if err != nil {
		t.Fatal(err)
	}
	if one == two {
		t.Fatalf("a one-byte change kept the digest %q", one)
	}
}

// TestFileDigestRefusesAMissingFile pins that a missing artifact is an error,
// not an empty digest. An empty digest recorded as evidence would read as "the
// build produced something whose hash is empty".
func TestFileDigestRefusesAMissingFile(t *testing.T) {
	if _, err := fileDigest(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("fileDigest of a missing file returned no error")
	}
}

// TestWriteGoModNamesTheGeneratedModule pins the module file the generated tree
// builds from.
//
// The module path is "app/" + the application ID: the generated sources import
// their own packages through it, so a different spelling would not resolve.
func TestWriteGoModNamesTheGeneratedModule(t *testing.T) {
	dir := t.TempDir()
	const appID = "stock_ledger"
	if err := writeGoMod(dir, appID); err != nil {
		t.Fatalf("writeGoMod: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if !strings.Contains(text, "module app/"+appID+"\n") {
		t.Fatalf("go.mod does not name the generated module:\n%s", text)
	}
	// The generated tree needs the sqlite driver the templates import.
	if !strings.Contains(text, "modernc.org/sqlite "+generatedModuleSQLiteVersion) {
		t.Fatalf("go.mod does not require the sqlite driver version the tool pins:\n%s", text)
	}
	// The module file is the only dependency source for the generated tree, so
	// it must not name a different version than the constant.
	if !strings.Contains(text, generatedModuleSQLiteVersion) {
		t.Fatalf("go.mod does not carry %q:\n%s", generatedModuleSQLiteVersion, text)
	}
}

// TestWriteGoModMakesTheModuleDirectoryTheCalledOne pins that writeGoMod writes
// into the given directory rather than the working directory.
func TestWriteGoModMakesTheModuleDirectoryTheCalledOne(t *testing.T) {
	dir := t.TempDir()
	if err := writeGoMod(dir, "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Fatalf("go.mod was not written into the module directory: %v", err)
	}
}

// Short environment entries are ordinary inputs, not malformed data. The
// former prefix switch sliced beyond their length before the build started.
func TestBuildEnvInheritsShortEntries(t *testing.T) {
	t.Setenv("X", "ab")
	t.Setenv("GO111MODULE", "off")
	got := buildEnv()
	found := false
	for _, entry := range got {
		if entry == "X=ab" {
			found = true
		}
	}
	if !found {
		t.Fatal("build environment did not inherit X=ab")
	}
	if len(got) == 0 || got[len(got)-1] != "GO111MODULE=on" {
		t.Fatal("build environment did not append GO111MODULE=on")
	}
}
