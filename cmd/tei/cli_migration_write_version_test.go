package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigrationVersionExclusiveWrite(t *testing.T) {
	dir := t.TempDir()
	const writers = 12
	results := make(chan string, writers)
	start := make(chan struct{})
	for i := 0; i < writers; i++ {
		go func() {
			<-start
			content := strings.Repeat(string(rune('a'+i)), 4096)
			_, err := writeMigrationVersion(dir, "database.tei", "v1", content)
			if err != nil {
				if !strings.Contains(err.Error(), "already exists") {
					t.Errorf("unexpected refusal: %v", err)
				}
				results <- ""
				return
			}
			results <- content
		}()
	}
	close(start)
	var winner string
	for range writers {
		if content := <-results; content != "" {
			if winner != "" {
				t.Fatal("two writers claimed the same version")
			}
			winner = content
		}
	}
	got, err := os.ReadFile(filepath.Join(dir, "migrations", "v1", "migration.tei"))
	if err != nil || winner == "" || string(got) != winner {
		t.Fatalf("expected exactly the winning declaration: %v", err)
	}
}

func TestMigrationVersionStaysInDatabaseUnit(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"", ".", "..", "../other", "a/b", `a\b`, "alias.", "*", "/tmp"} {
		if _, err := writeMigrationVersion(dir, "database.tei", id, "bad"); err == nil {
			t.Errorf("accepted version %q", id)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal("invalid version created files")
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "migrations")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := writeMigrationVersion(dir, "database.tei", "v2", "bad"); err == nil {
		t.Fatal("followed migrations outside the database unit")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatal("external directory changed")
	}
}

func TestMigrationVersionRejectsSiblingAlias(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "migrations", "other")
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", filepath.Join(dir, "migrations", "v2")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := writeMigrationVersion(dir, "database.tei", "v2", "bad"); err == nil {
		t.Fatal("accepted a sibling version alias")
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
		t.Fatal("sibling directory changed")
	}
}
