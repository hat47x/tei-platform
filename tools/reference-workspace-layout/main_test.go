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
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, registered, map[string]bool{}, map[string]bool{})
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
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, false, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, false, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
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

// A directory that holds a registered worktree beneath it is a container, not
// scratch: the workspace groups worktrees under a parent (tei-coord,
// tei-historical-runner-*) and that parent has no Git metadata of its own.
// Without this kind the parent was reported as debris the reader was told to
// move, which would break the worktree it holds.
func TestClassifyWorktreeContainer(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "tei-coord")
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	containers := worktreeContainers(root, map[string]bool{
		filepath.ToSlash(filepath.Join(parent, "wt-one")): true,
		filepath.ToSlash(filepath.Join(parent, "wt-two")): true,
	})
	got := classify(parent, true, map[string]bool{}, map[string]bool{}, containers, map[string]bool{})
	if got.Kind != kindContainer {
		t.Fatalf("kind = %q, want %q", got.Kind, kindContainer)
	}
	if got.violation() {
		t.Fatalf("a worktree container was reported as a violation: %s", got.Reason)
	}
}

// A dot-directory without Git metadata is workspace-local tool or cache state,
// reported but not condemned: it is the same convention that keeps .git and
// .scratch beside the checkouts.
func TestClassifyDotDirectoryIsLocalState(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".gotmp")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got.Kind != kindLocalState {
		t.Fatalf("kind = %q, want %q", got.Kind, kindLocalState)
	}
	if got.violation() {
		t.Fatalf("workspace-local state was reported as a violation: %s", got.Reason)
	}
}

// A visible-name directory without Git metadata stays a violation: the local
// state exemption must not swallow the debris the command exists to name.
func TestClassifyVisibleDirectoryWithoutGitStaysAViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tmp_repro")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got.Kind != kindScratch {
		t.Fatalf("kind = %q, want %q", got.Kind, kindScratch)
	}
	if !got.violation() {
		t.Fatal("a visible-name directory without Git metadata was not reported as a violation")
	}
}

// A dated workspace record is not a violation: it is written to be read by the
// next session, and telling a reader to move the log that explains the rule
// cannot be followed.
func TestClassifyRecordFileIsNotAViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "TEI_REPO_HYGIENE_2026-12-05.md")
	if err := os.WriteFile(path, []byte("# record"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := classify(path, false, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got.Kind != kindFile {
		t.Fatalf("kind = %q, want %q", got.Kind, kindFile)
	}
	if got.violation() {
		t.Fatalf("the workspace record was reported as a violation: %s", got.Reason)
	}
}

// worktreeContainers names only the root entries that have a registered
// worktree beneath them, and ignores paths outside the workspace.
func TestWorktreeContainers(t *testing.T) {
	root := t.TempDir()
	registered := map[string]bool{
		filepath.ToSlash(filepath.Join(root, "tei-coord", "wt-a")): true,
		filepath.ToSlash(filepath.Join(root, "plain-worktree")):    true,
		filepath.ToSlash(filepath.Join(t.TempDir(), "wt-outside")): true,
	}
	got := worktreeContainers(root, registered)
	if !got["tei-coord"] {
		t.Fatal("tei-coord was not reported as a container")
	}
	if got["plain-worktree"] {
		t.Fatal("a root worktree was reported as a container; it is the worktree itself")
	}
	if len(got) != 1 {
		t.Fatalf("containers = %v, want only tei-coord", got)
	}
}

// An entry the workspace README names is documented, not debris: the README is
// where the workspace says what belongs at the root (the research project it
// does not keep in Git, for example). The evidence is the README's own text.
func TestClassifyDocumentedEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "algocompose")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{"algocompose": true})
	if got.Kind != kindDocumented {
		t.Fatalf("kind = %q, want %q", got.Kind, kindDocumented)
	}
	if got.violation() {
		t.Fatalf("a documented entry was reported as a violation: %s", got.Reason)
	}
}

// An entry the README does not name keeps the scratch verdict: documentation is
// the only thing that separates a documented project from debris.
func TestClassifyUndocumentedVisibleDirectoryStaysAViolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "leftover")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{})
	if got.Kind != kindScratch || !got.violation() {
		t.Fatalf("kind = %q violation = %v, want scratch violation", got.Kind, got.violation())
	}
}

// mentionsEntry requires the trailing slash so a substring does not match by
// accident, and readOrientationFile returns "" when the workspace has no README.
func TestMentionsEntryAndMissingReadme(t *testing.T) {
	readme := "# workspace\n\n| research | [`algocompose/`](algocompose/) |\n"
	if !mentionsEntry(readme, "algocompose") {
		t.Fatal("a README link did not count as naming the entry")
	}
	if mentionsEntry(readme, "algo") {
		t.Fatal("a substring matched a directory name; the trailing slash was not required")
	}
	if got := readOrientationFile(t.TempDir()); got != "" {
		t.Fatalf("a missing README returned %q, want empty", got)
	}
}

// A documented project may carry Git metadata without an origin (a prototype
// kept as a local repository). The README still says it belongs at the root, so
// the documented verdict has to win over the no-origin scratch verdict.
func TestClassifyDocumentedLocalGitRepository(t *testing.T) {
	path := newGitRepo(t, "")
	got := classify(path, true, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{filepath.Base(path): true})
	if got.Kind != kindDocumented {
		t.Fatalf("kind = %q, want %q", got.Kind, kindDocumented)
	}
	if got.violation() {
		t.Fatalf("a documented local repository was reported as a violation: %s", got.Reason)
	}
}

// The documented verdict must not excuse a second clone of the TEI repository:
// the hazard is the second checkout, which the README cannot make safe.
func TestClassifyDocumentedTeiCloneStaysAViolation(t *testing.T) {
	path := newGitRepo(t, "https://github.com/hat47x/tei-platform.git")
	got := classify(path, true, map[string]bool{"github.com/hat47x/tei-platform": true}, map[string]bool{}, map[string]bool{}, map[string]bool{filepath.Base(path): true})
	if got.Kind != kindClone {
		t.Fatalf("kind = %q, want %q", got.Kind, kindClone)
	}
	if !got.violation() {
		t.Fatal("a documented second clone of the TEI repository was not reported as a violation")
	}
}

// TestMentionsEntryRequiresPathBoundary pins the boundary rule: a short root
// directory name must not match the tail of another entry's path ("ta" inside
// "data/"), while the shapes a README actually writes still count.
func TestMentionsEntryRequiresPathBoundary(t *testing.T) {
	cases := []struct {
		name   string
		readme string
		base   string
		want   bool
	}{
		{"link", "| research | [`algocompose/`](algocompose/) |", "algocompose", true},
		{"table cell", "| `perf-forecast/` | prototype |", "perf-forecast", true},
		{"plain prose", "see shellgei-data/ for the corpus", "shellgei-data", true},
		{"start of text", "X-TEA/ holds the upstream corpus", "X-TEA", true},
		{"tail of another entry", "| `data/` | data directory |", "ta", false},
		{"prefix of another entry", "| `algocompose/` | research |", "algo", false},
		{"absent", "no projects named here", "absent", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mentionsEntry(tc.readme, tc.base); got != tc.want {
				t.Fatalf("mentionsEntry(%q, %q) = %v, want %v", tc.readme, tc.base, got, tc.want)
			}
		})
	}
}
