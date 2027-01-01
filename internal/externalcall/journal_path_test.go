package externalcall

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJournalLockResolvesDirectoryAndFileAliases(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	journal := filepath.Join(real, "journal.jsonl")
	release, err := AcquireJournalLock(journal)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := AcquireJournalLock(filepath.Join(alias, "journal.jsonl")); Code(err) != "JOURNAL_LOCKED" {
		t.Fatalf("directory alias acquired another lock: %v", err)
	}
	if err := os.WriteFile(journal, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fileAlias := filepath.Join(root, "file-alias")
	if err := os.Symlink(journal, fileAlias); err != nil {
		t.Skipf("file symlinks unavailable: %v", err)
	}
	if _, err := AcquireJournalLock(fileAlias); Code(err) != "JOURNAL_LOCKED" {
		t.Fatalf("file alias acquired another lock: %v", err)
	}
}

func TestJournalPathRejectsDanglingAliasAndDirectory(t *testing.T) {
	root := t.TempDir()
	if _, err := CanonicalJournalPath(root); err == nil {
		t.Fatal("directory accepted as journal")
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(root, "missing"), alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := CanonicalJournalPath(alias); err == nil {
		t.Fatal("dangling alias accepted as journal")
	}
}
