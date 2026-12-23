//go:build unix

package sourceedit_test

import (
	"bytes"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"tei/internal/sourceedit"
)

// A write can fail after it has already cut the file short, as on a full
// disk. The file whose own write failed must be put back too, or the error
// must not say that every file is as it was.
func TestApplyRenameRestoresTheFileWhoseOwnWriteStopsPartway(t *testing.T) {
	const limit = 64 * 1024
	root := t.TempDir()
	path := filepath.Join(root, "a.tei")
	// The original fits under the limit; the longer spelling does not.
	before := append([]byte("qty "), bytes.Repeat([]byte("x"), limit-4)...)
	if err := os.WriteFile(path, before, 0o644); err != nil {
		t.Fatal(err)
	}
	plan := sourceedit.RenamePlan{
		Declared: "qty", To: "order_qty", Complete: true, Artifacts: []string{"a.tei"},
		Occurrences: []sourceedit.RenameOccurrence{{ArtifactPath: "a.tei", Start: 0, End: 3, Text: "qty", Replacement: "order_qty"}},
	}

	signal.Ignore(syscall.SIGXFSZ)
	defer signal.Reset(syscall.SIGXFSZ)
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: limit, Max: old.Max}); err != nil {
		t.Skipf("cannot limit the file size here: %v", err)
	}
	applyErr := sourceedit.ApplyRename(plan, root)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatal(err)
	}

	if applyErr == nil {
		t.Fatal("the apply succeeded though the write could not finish")
	}
	if !strings.Contains(applyErr.Error(), "every file is as it was") {
		t.Fatalf("the error does not say what state the files are in: %v", applyErr)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, before) {
		t.Fatalf("the error says every file is as it was, but the contents differ (%d bytes before, %d after)", len(before), len(after))
	}
}
