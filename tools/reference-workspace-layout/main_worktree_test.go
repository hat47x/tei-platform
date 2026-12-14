package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The main worktree has to be listed among the registered worktrees, because
// this check runs from a worktree and `git worktree list` states the main
// worktree first.
//
// Measured on 2026-12-06: excluding it made `tei-platform` (the canonical
// checkout, and the parent every worktree was added from) be classified as a
// separate clone and reported as a violation when the check ran from any
// worktree. A rule that condemns the canonical checkout is not a usable rule.
func TestRegisteredWorktreesIncludesTheMainWorktree(t *testing.T) {
	repo := newGitRepo(t, "https://github.com/hat47x/tei-platform.git")

	// A worktree can only be added from a commit, so make one first.
	seed := filepath.Join(repo, "seed.txt")
	if err := os.WriteFile(seed, []byte("seed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"git", "-C", repo, "add", "seed.txt"},
		{"git", "-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "seed"},
	} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}

	linked := filepath.Join(t.TempDir(), "linked")
	if out, err := exec.Command("git", "-C", repo, "worktree", "add", "--detach", linked, "HEAD").CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v\n%s", err, out)
	}

	paths, err := registeredWorktrees(repo)
	if err != nil {
		t.Fatal(err)
	}

	// Both the main worktree and the linked one are registered worktrees.
	for _, want := range []string{repo, linked} {
		if !paths[filepath.ToSlash(filepath.Clean(want))] {
			t.Errorf("the worktree registry does not list %q, so it would be read as a separate clone: %v", want, paths)
		}
	}
}
