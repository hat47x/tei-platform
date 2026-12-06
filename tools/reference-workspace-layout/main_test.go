package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The classification is the whole value of this command: if it guesses, a reader
// cannot tell the repository from a scratch directory, which is the problem it
// exists to solve. These tests pin each kind with a real directory on disk.

// newGitRepo creates a directory with Git metadata and, when remote is not
// empty, an origin remote. It is a real repository so `git remote get-url`
// answers the way it does in the workspace.
func newGitRepo(t *testing.T, remote string) string {
	t.Helper()
	path := t.TempDir()
	if _, err := exec.Command("git", "-C", path, "init").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v", err)
	}
	if remote != "" {
		if _, err := exec.Command("git", "-C", path, "remote", "add", "origin", remote).CombinedOutput(); err != nil {
			t.Fatalf("git remote add: %v", err)
		}
	}
	return path
}

// A directory with no Git metadata is scratch. This is the case that made the
// root unreadable: 31 of 105 directories had no marker of any kind, so nothing
// distinguished them from a checkout except opening them.
func TestClassifyScratchDirectory(t *testing.T) {
	path := t.TempDir()
	got := classify(path, true, map[string]bool{}, map[string]bool{})
	if got.Kind != kindScratch {
		t.Fatalf("kind = %q, want %q", got.Kind, kindScratch)
	}
	if !got.violation() {
		t.Fatal("a scratch directory at the workspace root was not reported as a violation")
	}
}

// The sanctioned scratch directory is not a violation. Without this exemption
// the command reported .scratch/ itself and told the reader to move it into
// .scratch/, which cannot be followed.
func TestClassifyTheScratchDirectoryIsNotAViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), scratchDirectory)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := classify(path, true, map[string]bool{}, map[string]bool{})
	if got.Kind != kindScratch {
		t.Fatalf("kind = %q, want %q", got.Kind, kindScratch)
	}
	if got.violation() {
		t.Fatalf("the scratch directory was reported as a violation: %s", got.Reason)
	}
}

// A registered worktree of the TEI checkout is not a violation: it is the
// sanctioned way to work on a second branch.
func TestClassifyRegisteredWorktree(t *testing.T) {
	path := newGitRepo(t, "https://github.com/hat47x/tei-platform.git")
	registered := map[string]bool{filepath.ToSlash(filepath.Clean(path)): true}
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, registered)
	if got.Kind != kindWorktree {
		t.Fatalf("kind = %q, want %q (remote %q)", got.Kind, kindWorktree, got.Remote)
	}
	if got.violation() {
		t.Fatalf("a registered worktree was reported as a violation: %s", got.Reason)
	}
}

// A second clone of the same repository is a violation, because two clones can
// check out the same branch while two worktrees cannot. This is the distinction
// `git remote get-url` + the worktree registry can make and a directory name
// cannot.
func TestClassifyUnregisteredClone(t *testing.T) {
	path := newGitRepo(t, "https://github.com/hat47x/tei-platform.git")
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, map[string]bool{})
	if got.Kind != kindClone {
		t.Fatalf("kind = %q, want %q", got.Kind, kindClone)
	}
	if !got.violation() {
		t.Fatal("a second clone of the same repository was not reported as a violation")
	}
}

// A different repository is its own project, not detritus: it is reported so a
// reader can tell it apart from scratch, but it is not a violation.
func TestClassifyOtherRepository(t *testing.T) {
	path := newGitRepo(t, "https://github.com/hat47x/eki-fabric.git")
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, map[string]bool{})
	if got.Kind != kindOther {
		t.Fatalf("kind = %q, want %q", got.Kind, kindOther)
	}
	if got.violation() {
		t.Fatalf("another project was reported as a violation: %s", got.Reason)
	}
}

// A loose file at the root is a violation, named as one. 62 loose files were
// measured beside the repositories.
func TestClassifyLooseFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pr-body.md")
	if err := os.WriteFile(path, []byte("draft"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := classify(path, false, map[string]bool{}, map[string]bool{})
	if got.Kind != kindFile {
		t.Fatalf("kind = %q, want %q", got.Kind, kindFile)
	}
	if !got.violation() {
		t.Fatal("a loose file at the workspace root was not reported as a violation")
	}
}

// The workspace's own README is not a violation. It is how a reader learns
// which directory is a checkout before opening one, so removing it or moving it
// into .scratch/ would take away the orientation the rule exists to provide.
func TestClassifyOrientationReadmeIsNotAViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), orientationFile)
	if err := os.WriteFile(path, []byte("# workspace"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := classify(path, false, map[string]bool{}, map[string]bool{})
	if got.Kind != kindFile {
		t.Fatalf("kind = %q, want %q", got.Kind, kindFile)
	}
	if got.violation() {
		t.Fatalf("the workspace README was reported as a violation: %s", got.Reason)
	}
}

// Git metadata without an origin is not silently called a repository: it has no
// remote to compare, so it is reported as something to identify or move.
func TestClassifyGitDirectoryWithoutRemote(t *testing.T) {
	path := newGitRepo(t, "")
	got := classify(path, true, map[string]bool{}, map[string]bool{})
	if got.Kind != kindScratch {
		t.Fatalf("kind = %q, want %q", got.Kind, kindScratch)
	}
	if !got.violation() {
		t.Fatal("a directory with git metadata but no remote was not reported")
	}
}

// normalizeRemote makes an SSH and an HTTPS remote of the same repository
// compare equal, so a worktree added over SSH is still recognised as the TEI
// repository.
func TestNormalizeRemote(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"https", "https://github.com/hat47x/tei-platform.git", "github.com/hat47x/tei-platform"},
		{"https without .git", "https://github.com/hat47x/tei-platform", "github.com/hat47x/tei-platform"},
		{"scp-like ssh", "git@github.com:hat47x/tei-platform.git", "github.com/hat47x/tei-platform"},
		{"ssh url", "ssh://git@github.com/hat47x/tei-platform.git", "github.com/hat47x/tei-platform"},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeRemote(tc.in); got != tc.want {
				t.Fatalf("normalizeRemote(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
