package checkout_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/checkout"
	"tei/internal/codegen/record"
)

// git runs one git command in dir and fails the test when it does not work.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.invalid",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepository makes a checkout with one committed file.
func newRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "--quiet")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.invalid")
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("committed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "--quiet", "-m", "first")
	return dir
}

// The observation names the commit and the changes that were not committed.
// The expected values come from the repository the test built, not from the
// observation.
func TestObserveNamesTheCommitAndTheChanges(t *testing.T) {
	dir := newRepository(t)
	commit := git(t, dir, "rev-parse", "HEAD")

	// A tracked file is modified, and an untracked file is added.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	observation, err := checkout.Observe(context.Background(), dir)
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if observation.Commit != commit {
		t.Fatalf("commit %q, want %q", observation.Commit, commit)
	}
	states := map[string]string{}
	for _, change := range observation.Changes {
		states[change.Path] = change.State
	}
	if states["a.txt"] != record.ChangeModified || states["b.txt"] != record.ChangeAdded {
		t.Fatalf("the changes are %+v", observation.Changes)
	}
	// The digest is of the bytes on disk, not of the committed bytes.
	for _, change := range observation.Changes {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(change.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if change.SHA256 != record.Fingerprint(content) {
			t.Fatalf("%s has digest %q, want %q", change.Path, change.SHA256, record.Fingerprint(content))
		}
	}
}

// A clean checkout has a commit and no changes. The empty list is not an
// unobserved one: it says the tree was clean.
func TestObserveReportsACleanCheckout(t *testing.T) {
	dir := newRepository(t)
	commit := git(t, dir, "rev-parse", "HEAD")
	observation, err := checkout.Observe(context.Background(), dir)
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if observation.Commit != commit {
		t.Fatalf("commit %q, want %q", observation.Commit, commit)
	}
	if len(observation.Changes) != 0 {
		t.Fatalf("a clean checkout reported %+v", observation.Changes)
	}
}

// A deleted path has no bytes, so it has no digest. The record names the
// deletion rather than the bytes that are gone.
func TestObserveNamesADeletedPath(t *testing.T) {
	dir := newRepository(t)
	if err := os.Remove(filepath.Join(dir, "a.txt")); err != nil {
		t.Fatal(err)
	}
	observation, err := checkout.Observe(context.Background(), dir)
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if len(observation.Changes) != 1 {
		t.Fatalf("the changes are %+v", observation.Changes)
	}
	change := observation.Changes[0]
	if change.Path != "a.txt" || change.State != record.ChangeDeleted {
		t.Fatalf("the change is %+v", change)
	}
	if change.SHA256 != "" {
		t.Fatalf("a deleted path carries a digest: %q", change.SHA256)
	}
}

// A path that is not a checkout is not an error: a generation may run outside
// any repository, and the record then says "no commit".
func TestObserveOutsideACheckout(t *testing.T) {
	dir := t.TempDir()
	observation, err := checkout.Observe(context.Background(), dir)
	if err != nil {
		t.Fatalf("Observe outside a checkout: %v", err)
	}
	if observation.Commit != "" || len(observation.Changes) != 0 {
		t.Fatalf("a path outside a checkout reported %+v", observation)
	}
}
