// This file checks the directory-breadth ratchet declared in
// directory_breadth.go.
package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoDirectoryHoldsTooManySubdirectories reports three things:
//
//   - a directory with more direct subdirectories than the limit that is not in
//     the allowlist, which means it grew past the limit without a decision,
//   - an allowlist entry that is no longer over the limit, which means the
//     subdirectories were grouped and the entry must be removed, and
//   - an allowlist entry that names a directory that does not exist.
func TestNoDirectoryHoldsTooManySubdirectories(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	directories, err := measureDirectoryBreadth(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(directories) == 0 {
		t.Fatal("no directory was found; the measurement is wrong")
	}

	allowed := map[string]bool{}
	for _, rel := range directorySubdirAllowlist {
		allowed[rel] = true
	}

	var overLimit []string
	for _, dir := range directories {
		if dir.subdir <= directorySubdirLimit {
			continue
		}
		overLimit = append(overLimit, dir.rel)
		if !allowed[dir.rel] {
			t.Errorf("limit (%d subdirectories) を超えたディレクトリが許可リストにありません: %s (%d)。中間ディレクトリでまとめるか、理由を添えて許可リストへ入れてください",
				directorySubdirLimit, dir.rel, dir.subdir)
		}
	}

	seen := map[string]bool{}
	for _, dir := range directories {
		seen[dir.rel] = true
	}
	for _, rel := range directorySubdirAllowlist {
		if !seen[rel] {
			t.Errorf("許可リストの %s は実在しません。まとめたか移したなら許可リストから外してください", rel)
			continue
		}
		for _, dir := range directories {
			if dir.rel != rel {
				continue
			}
			if dir.subdir <= directorySubdirLimit {
				t.Errorf("許可リストの %s はもう上限以下です（%d subdirectories）。まとめたなら許可リストから外してください",
					rel, dir.subdir)
			}
			break
		}
	}

	if t.Failed() {
		sort.Strings(overLimit)
		t.Logf("現在上限を超えているディレクトリ (%d 件): %s", len(overLimit), strings.Join(overLimit, ", "))
	}
}

// TestDirectoryBreadthReportsANewDirectory must fail when a new directory crosses
// the limit; without it the check above could pass by never looking.
func TestDirectoryBreadthReportsANewDirectory(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "plan", "evidence")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= directorySubdirLimit; i++ {
		if err := os.Mkdir(filepath.Join(parent, "round-"+itoa(i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	directories, err := measureDirectoryBreadth(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range directories {
		if got.rel != "plan/evidence" {
			continue
		}
		if got.subdir != directorySubdirLimit+1 {
			t.Fatalf("subdir = %d, want %d", got.subdir, directorySubdirLimit+1)
		}
		return
	}
	t.Fatalf("the directory was not measured: %v", directories)
}

// A file is not a subdirectory: the breadth measure counts what a listing shows
// under the directory as navigable entries, and a package's files are bounded by
// package_size.go. Counting files here would report the same package under two
// checks with two different limits.
func TestDirectoryBreadthCountsSubdirectoriesOnly(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "plan", "design")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	directories, err := measureDirectoryBreadth(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The measure records a directory only when it has at least one
	// subdirectory, so a files-only directory must be absent, not present with
	// zero. Either form failing here means files were counted as subdirectories.
	for _, got := range directories {
		if got.rel == "plan/design" {
			t.Fatalf("a file was counted as a subdirectory: subdir = %d, want the directory absent", got.subdir)
		}
	}
}
