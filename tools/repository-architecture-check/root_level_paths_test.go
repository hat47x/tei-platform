package architecturecheck

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// rootEntriesAreDeclared is the list of tracked paths directly under the
// repository root. Everything here is part of the repository's published
// layout: the modules, the source and plan directories, and the few files a
// clone needs at its top. A scratch file left at the root (a commit message
// draft, a patch, a scratch program) is not: it lands in every clone, appears
// in the root listing next to AGENTS.md, and nothing reads it.
//
// The list is declared rather than derived so that adding a root entry is a
// decision someone makes here, with a reason, instead of a side effect of a
// commit. Observed twice in one evening: a session added `.dogfood/`-style
// scratch files and a commit-message draft to a feature branch, and the
// repository had no check that noticed.
var rootEntriesAreDeclared = []string{
	".gitattributes",
	".github",
	".gitignore",
	"AGENTS.md",
	// ael/ is TEI's own AEL declaration: `tei ael check` reads it, the health
	// check runs it, and AGENTS.md asks every change to keep it true.
	"ael",
	"CLAUDE.md",
	"CONTRIBUTING.md",
	"LICENSE",
	"README.md",
	"THIRD_PARTY_NOTICES.md",
	"cmd",
	"compose.yml",
	"conformance",
	"core",
	"docs",
	"examples",
	"go.mod",
	"go.sum",
	"internal",
	"plan",
	"plugins",
	"product",
	"reference",
	"requirements",
	"research",
	"skills",
	"spikes",
	"templates",
	"testdata",
	"tmp_repro",
	"tools",
}

// TestRootLevelTrackedPathsAreDeclared fails when a tracked path directly under
// the repository root is not in rootEntriesAreDeclared. It reads `git ls-files`
// so an ignored-but-tracked file is still caught, the same way the tracked
// build-output check reads git rather than the working tree.
func TestRootLevelTrackedPathsAreDeclared(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v\n%s", err, stderr.String())
	}

	declared := make(map[string]bool, len(rootEntriesAreDeclared))
	for _, entry := range rootEntriesAreDeclared {
		declared[entry] = true
	}

	seen := map[string]bool{}
	var undeclared []string
	for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		// The controlled entry is the first path segment, whether the tracked
		// path is a root-level file or a file inside a root-level directory.
		// Skipping nested paths lets a scratch directory through: a file at
		// `.scratch/draft.md` is not at the root, but its directory is, and a
		// directory that nothing declared lands in every clone all the same.
		before, _, _ := strings.Cut(name, "/")
		if declared[before] || seen[before] {
			continue
		}
		seen[before] = true
		undeclared = append(undeclared, before)
	}

	sort.Strings(undeclared)
	if len(undeclared) > 0 {
		t.Fatalf("root-level tracked paths must be declared in rootEntriesAreDeclared:\n%s\n"+
			"A scratch file belongs in a temporary directory or under an existing directory, not at the root. "+
			"If the path is a real part of the published layout, add it to the list in this test with a reason.",
			strings.Join(undeclared, "\n"))
	}
}

// A declared entry that no longer exists is stale documentation: the next
// reader would take it as the current layout.
func TestDeclaredRootEntriesExist(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v\n%s", err, stderr.String())
	}

	declared := make(map[string]bool, len(rootEntriesAreDeclared))
	seen := make(map[string]bool, len(rootEntriesAreDeclared))
	for _, entry := range rootEntriesAreDeclared {
		declared[entry] = true
	}
	for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if name == "" {
			continue
		}
		before, _, _ := strings.Cut(name, "/")
		if declared[before] {
			seen[before] = true
		}
	}

	var stale []string
	for _, entry := range rootEntriesAreDeclared {
		if !seen[entry] {
			stale = append(stale, entry)
		}
	}
	if len(stale) > 0 {
		t.Fatalf("rootEntriesAreDeclared lists paths that are not tracked:\n%s\nRemove them or restore the path.",
			strings.Join(stale, "\n"))
	}
}
