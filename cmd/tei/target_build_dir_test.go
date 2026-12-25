package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A first-time caller met `make the build directory: mkdir …: Access is denied.`
// and could not tell which directory to fix (#9080). The refusal must name the
// directory the generator actually uses: the parent of -out, not TMP/TEMP.
func TestTheBuildDirectoryRefusalNamesWhatToFix(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "orders")
	cause := errors.New("Access is denied.")
	err := buildDirFailure(parent, cause)
	if err == nil {
		t.Fatal("the refusal swallowed its cause")
	}
	message := err.Error()
	if !strings.Contains(message, parent) {
		t.Fatalf("the refusal does not name the directory (%s): %s", parent, message)
	}
	if !strings.Contains(message, "parent of -out") {
		t.Fatalf("the refusal does not say where the directory comes from: %s", message)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal does not keep the cause wrapped: %v", err)
	}
}

// The build scratch directory lives under the parent of -out, so a parent that
// does not exist fails before anything is generated; the refusal must name it
// rather than the bare mkdir error.
func TestTheBuildRefusalNamesAMissingParent(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-created", "out")
	if _, statErr := os.Stat(filepath.Dir(missing)); statErr == nil {
		t.Fatal("the test parent unexpectedly exists")
	}
	err := buildDirFailure(filepath.Dir(missing), errors.New("The system cannot find the path specified."))
	if message := err.Error(); !strings.Contains(message, "not-created") {
		t.Fatalf("the refusal does not name the missing parent: %s", message)
	}
}
