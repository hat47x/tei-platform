//go:build unix || windows

package externalcall

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJournalRejectsHardlinkAliases(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "journal.jsonl")
	alias := filepath.Join(root, "alias.jsonl")
	plan := buildOrderPlan(t, "http://127.0.0.1:18080")
	record := NewIntentRecord(plan, ReplayFirst, 1, mustTime(t))
	if err := AppendJournal(path, record); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, alias); err != nil {
		t.Skipf("hardlinks unavailable: %v", err)
	}
	for _, name := range []string{path, alias} {
		if release, err := AcquireJournalLock(name); Code(err) != "JOURNAL_LINK_INVALID" {
			if release != nil {
				_ = release()
			}
			t.Fatalf("hardlinked journal acquired a lock: %v", err)
		}
		if err := AppendJournal(name, record); Code(err) != "JOURNAL_LINK_INVALID" {
			t.Fatalf("hardlinked journal append: %v", err)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(original) {
		t.Fatalf("journal was modified: %v", err)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	release, err := AcquireJournalLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := AppendJournal(path, record); err != nil {
		t.Fatal(err)
	}
}
