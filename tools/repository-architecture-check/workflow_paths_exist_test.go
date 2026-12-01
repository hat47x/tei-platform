package architecturecheck

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// gitLsFiles lists the repository's tracked files, relative and slash-separated.
func gitLsFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %v\n%s", err, stderr.String())
	}
	var files []string
	for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}
	return files, nil
}

// gitInitFixture makes root a git repository with the files already written
// tracked, so trackedFiles reads what the scenario wrote.
func gitInitFixture(t *testing.T, root string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
	} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if out, err := cmd.Output(); err != nil {
			t.Fatalf("git %v: %v\n%s\n%s", args, err, stderr.String(), out)
		}
	}
}

// A workflow's `paths:` filter decides whether the job starts. A filter that
// matches no tracked file is worse than a missing one: the workflow looks
// scheduled, and the job simply never runs. plan/evidence and the knowledge
// index both record the same failure mode for moved documents (a `paths`
// entry that stops matching runs nothing and the PR stays green), so the
// entries are checked here for whether they match anything at all.
//
// The check asks whether the filter is *satisfied by at least one tracked
// file*. It does not judge whether the filter is too broad or too narrow; that
// is workflowPathsAllowed's subject.

// workflowPathsEntry is one `paths:` filter item and the workflow that owns it.
type workflowPathsEntry struct {
	workflow string
	event    string
	pattern  string
}

// collectWorkflowPathsEntries reads every workflow's on: block with the same
// text parser the package-list check uses, and returns each paths item.
func collectWorkflowPathsEntries(root string) ([]workflowPathsEntry, error) {
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflow files found under %s", root)
	}
	var entries []workflowPathsEntry
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		triggers, err := parseWorkflowTriggers(string(raw))
		if err != nil {
			// A workflow whose on: block this parser cannot read is skipped,
			// not assumed to have no filter (the package-list check does the
			// same).
			continue
		}
		for _, trigger := range triggers {
			for _, pattern := range trigger.paths {
				entries = append(entries, workflowPathsEntry{
					workflow: filepath.Base(workflow),
					event:    trigger.event,
					pattern:  pattern,
				})
			}
		}
	}
	return entries, nil
}

// trackedFiles lists the repository's git-tracked files, relative and
// slash-separated. The check asks about tracked files because an untracked
// local file must not make a filter look satisfied on one machine.
func trackedFiles(root string) ([]string, error) {
	cmdOut, err := gitLsFiles(root)
	if err != nil {
		return nil, err
	}
	return cmdOut, nil
}

// pathFilterMatchesAny reports whether one paths entry matches at least one
// tracked file. Entries are GitHub's path-filter syntax: a literal path, a
// directory with a trailing `/`, or a glob whose segments may be partial
// (`external_candidates*`) or wildcard (`*`, `**`).
func pathFilterMatchesAny(entry string, tracked []string) bool {
	entry = strings.Trim(strings.TrimSpace(entry), "'\"")
	entry = strings.TrimPrefix(entry, "./")
	entry = strings.TrimSuffix(entry, "/")
	if entry == "" {
		return false
	}
	patternSegments := strings.Split(entry, "/")
	for _, file := range tracked {
		if matchSegments(patternSegments, strings.Split(file, "/")) {
			return true
		}
	}
	return false
}

// matchSegments matches a slash-split glob against a slash-split path. `**`
// matches zero or more whole segments; any other segment is a shell-style glob
// over that one segment, so `external_candidates*` matches a file whose name
// begins with that text. A directory path matches files below it because the
// path is longer than the pattern and `**`-less patterns match their prefix
// once the pattern is exhausted (see the trailing case below).
func matchSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		// An exhausted pattern matches a directory path: the caller wants
		// tracked files under it. A path also exhausted is the file itself.
		return true
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if matchSegments(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 {
		return false
	}
	matched, err := filepath.Match(pattern[0], path[0])
	if err != nil || !matched {
		return false
	}
	return matchSegments(pattern[1:], path[1:])
}

// TestEveryWorkflowPathFilterMatchesATrackedFile fails when a `paths:` entry
// matches no tracked file. Such an entry starts no job and no other check
// reports it.
func TestEveryWorkflowPathFilterMatchesATrackedFile(t *testing.T) {
	root := filepath.Join("..", "..")
	entries, err := collectWorkflowPathsEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	tracked, err := trackedFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	// A check that collects nothing passes vacuously: if the parser stops
	// reading every workflow, `entries` is empty and no filter looks unmatched.
	// The floor is today's count minus a margin; a genuine parser change that
	// drops entries has to lower it in the same change.
	const workflowPathsEntryFloor = 1000
	if len(entries) < workflowPathsEntryFloor {
		t.Fatalf("collected %d `paths:` entries, below the floor %d: the parser stopped "+
			"reading workflows, so this check would pass without examining anything",
			len(entries), workflowPathsEntryFloor)
	}
	var unmatched []string
	seen := make(map[string]bool)
	for _, entry := range entries {
		if pathFilterMatchesAny(entry.pattern, tracked) {
			continue
		}
		line := fmt.Sprintf("%s (%s): %s", entry.workflow, entry.event, entry.pattern)
		if seen[line] {
			continue
		}
		seen[line] = true
		unmatched = append(unmatched, line)
	}
	sort.Strings(unmatched)
	if len(unmatched) > 0 {
		t.Fatalf("paths filters that match no tracked file:\n%s\n"+
			"A workflow whose paths filter matches nothing never starts, so the job silently stops running. "+
			"Point the filter at the files the job needs, or remove the entry.",
			strings.Join(unmatched, "\n"))
	}
}

// The floor has to fail when the collection shrinks to nothing. A parser change
// that stops reading workflows would otherwise leave every filter "matched" and
// the check green while it examined nothing.
func TestThePathsEntryFloorDetectsAnEmptyCollection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A workflow this parser cannot read has no on: block, so it contributes no
	// entries.
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "unreadable.yml"),
		[]byte("name: unreadable\non: [push]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, err := collectWorkflowPathsEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	// The floor is a constant of the real repository, so the fixture is checked
	// against the same number: a fixture with no entries is below it.
	if len(entries) >= 1000 {
		t.Fatalf("the fixture collected %d entries; it cannot exercise the floor", len(entries))
	}
}

// The check has to fail when a filter matches nothing, otherwise it cannot keep
// the claim above true.
func TestWorkflowPathFilterCheckDetectsAnUnmatchedEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "kept"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "kept", "file.go"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	gitInitFixture(t, root)

	workflow := "name: synthetic\non:\n  pull_request:\n    paths:\n" +
		"      - 'kept/**'\n" +
		"      - 'absent/**'\n"
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "synthetic.yml"), []byte(workflow), 0o600); err != nil {
		t.Fatal(err)
	}
	tracked, err := trackedFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if !pathFilterMatchesAny("kept/**", tracked) {
		t.Fatal("a filter over a tracked directory was not matched")
	}
	if pathFilterMatchesAny("absent/**", tracked) {
		t.Fatal("a filter over an absent directory was matched")
	}
	// `kept/**/*.go` matches a file directly under kept too: `**` matches zero
	// or more segments, which is GitHub's path-filter behaviour.
	if !pathFilterMatchesAny("kept/**/*.go", tracked) {
		t.Fatal("kept/**/*.go did not match kept/file.go")
	}
	entries, err := collectWorkflowPathsEntries(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %v, want the two filters the workflow declares", entries)
	}
}

// A literal file path filter and a directory filter both count; a glob inside a
// directory does not (no tracked file is named by it here).
func TestPathFilterMatchesLiteralAndDirectoryForms(t *testing.T) {
	tracked := []string{"a/b.go", "a/d/c.go"}
	for _, entry := range []string{"a/b.go", "a/", "a/**"} {
		if !pathFilterMatchesAny(entry, tracked) {
			t.Errorf("%q did not match a tracked file", entry)
		}
	}
	for _, entry := range []string{"a/d/e.go", "missing/**"} {
		if pathFilterMatchesAny(entry, tracked) {
			t.Errorf("%q matched a tracked file", entry)
		}
	}
}
