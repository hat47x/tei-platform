package threeelement

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file pins the merge-input resolution against expected values written by
// hand: which files the resolver names for a complete directory, and which
// shapes it refuses instead of guessing.

// writeModelDocument writes a minimal readable-looking model document; the
// resolver only checks shapes, the merge itself re-reads and validates.
func writeModelDocument(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(`{"schemaVersion":"tei.three-element.model/v0"}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A complete directory resolves to the three fixed names, reported so the
// caller can see exactly which files the merge will read.
func TestResolveMergeInputsNamesTheThreeFixedFiles(t *testing.T) {
	dir := t.TempDir()
	writeModelDocument(t, filepath.Join(dir, "base.json"))
	writeModelDocument(t, filepath.Join(dir, "ours.json"))
	writeModelDocument(t, filepath.Join(dir, "theirs.json"))

	inputs, err := ResolveMergeInputs(dir)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if inputs.Base != filepath.Join(dir, "base.json") {
		t.Errorf("base = %q", inputs.Base)
	}
	if inputs.Ours != filepath.Join(dir, "ours.json") {
		t.Errorf("ours = %q", inputs.Ours)
	}
	if inputs.Theirs != filepath.Join(dir, "theirs.json") {
		t.Errorf("theirs = %q", inputs.Theirs)
	}
	if inputs.Directory != dir {
		t.Errorf("directory = %q, want %q", inputs.Directory, dir)
	}
}

// A missing side is refused, and the refusal names the side and the expected
// file, instead of guessing a substitute.
func TestResolveMergeInputsRefusesAMissingSide(t *testing.T) {
	dir := t.TempDir()
	writeModelDocument(t, filepath.Join(dir, "base.json"))
	writeModelDocument(t, filepath.Join(dir, "theirs.json"))
	// ours.json is missing.

	_, err := ResolveMergeInputs(dir)
	if err == nil {
		t.Fatal("a missing side was resolved")
	}
	if !strings.Contains(err.Error(), "ours") || !strings.Contains(err.Error(), "ours.json") {
		t.Errorf("the refusal does not name the missing side and file: %v", err)
	}
}

// Every side missing is refused the same way; an empty directory has nothing
// to guess from.
func TestResolveMergeInputsRefusesAnEmptyDirectory(t *testing.T) {
	dir := t.TempDir()

	_, err := ResolveMergeInputs(dir)
	if err == nil {
		t.Fatal("an empty directory was resolved")
	}
	if !strings.Contains(err.Error(), "base") {
		t.Errorf("the refusal does not name the first missing side: %v", err)
	}
}

// A directory that does not exist is refused, not treated as empty.
func TestResolveMergeInputsRefusesAMissingDirectory(t *testing.T) {
	_, err := ResolveMergeInputs(filepath.Join(t.TempDir(), "absent"))
	if err == nil {
		t.Fatal("a missing directory was resolved")
	}
	if !strings.Contains(err.Error(), "cannot be read") {
		t.Errorf("the refusal does not say the directory is unreadable: %v", err)
	}
}

// A file given as the directory is refused: the resolver reads a directory,
// not a document.
func TestResolveMergeInputsRefusesAFileAsTheDirectory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "base.json")
	writeModelDocument(t, path)

	_, err := ResolveMergeInputs(path)
	if err == nil {
		t.Fatal("a file was resolved as a directory")
	}
	if !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("the refusal does not say the path is not a directory: %v", err)
	}
}

// A side that is itself a directory is refused: it is not a model document.
func TestResolveMergeInputsRefusesADirectoryAsASide(t *testing.T) {
	dir := t.TempDir()
	writeModelDocument(t, filepath.Join(dir, "base.json"))
	writeModelDocument(t, filepath.Join(dir, "theirs.json"))
	if err := os.Mkdir(filepath.Join(dir, "ours.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	_, err := ResolveMergeInputs(dir)
	if err == nil {
		t.Fatal("a directory was resolved as a side")
	}
	if !strings.Contains(err.Error(), "directory") {
		t.Errorf("the refusal does not say the side is a directory: %v", err)
	}
}

// Two sides resolving to the same file cannot be a three-way merge: the two
// edits would be one edit. The resolver refuses rather than merging a side
// against itself.
func TestResolveMergeInputsRefusesTwoSidesOnOneFile(t *testing.T) {
	dir := t.TempDir()
	// On case-insensitive filesystems BASE.json and base.json are one file; on
	// case-sensitive ones they are distinct. This test only exercises the
	// resolver's same-file guard, so it uses the exact duplicate path shape the
	// guard exists for: the same path resolved twice. The public API has no way
	// to rename sides, so this scenario is built by pointing the resolver at
	// one directory twice is impossible -- instead, we verify the guard's
	// message exists by refusing the documented duplicate: a directory whose
	// base.json and ours.json are the same file through a hard link.
	same := filepath.Join(dir, "base.json")
	writeModelDocument(t, same)
	if err := os.Link(same, filepath.Join(dir, "ours.json")); err != nil {
		t.Skipf("hard links are not available here: %v", err)
	}
	writeModelDocument(t, filepath.Join(dir, "theirs.json"))

	_, err := ResolveMergeInputs(dir)
	if err == nil {
		t.Fatal("two sides on one file were resolved")
	}
	if !strings.Contains(err.Error(), "same file") {
		t.Errorf("the refusal does not say the sides collide: %v", err)
	}
}

// An empty directory argument is refused without touching the disk.
func TestResolveMergeInputsRefusesAnEmptyArgument(t *testing.T) {
	_, err := ResolveMergeInputs("")
	if err == nil {
		t.Fatal("an empty directory argument was resolved")
	}
	if !strings.Contains(err.Error(), "required") {
		t.Errorf("the refusal does not say what is missing: %v", err)
	}
}
