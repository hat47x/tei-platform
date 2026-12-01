package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The real-PostgreSQL tests of `cmd/tei` each copy the reference Workspace and
// then state what they add to its manifest: the authoring language, and the
// operator implementations they select. Before this helper every test appended
// the two blocks itself, and every one of them first refused to run when the
// reference manifest already stated `languages:`:
//
//	if strings.Contains(string(content), "languages:") {
//		t.Fatal("the reference workspace already selects a language")
//	}
//
// That guard expressed an assumption about the reference Workspace, not about
// the test's own change: the moment the reference Workspace selects a language
// itself, every such test stops. The reference Workspace is expected to keep
// gaining declarations (typed predicate examples, for instance), so the
// assumption cannot hold for long.
//
// This helper states what the test needs instead: the language is selected (if
// the manifest already selects it, nothing is added), and each operator listed
// is given its implementation unless the manifest already gives it one. A
// selection the manifest already states with a different implementation is
// refused rather than overwritten, so two statements cannot disagree silently.

// manifestEntry is the operator → implementation selection a test needs.
type manifestEntry struct {
	Operator       string
	Implementation string
}

// addAuthoringSelection makes the copied Workspace select the authoring language
// and the given operator implementations. It is idempotent: a language or
// selection the manifest already states is left as it is, so a test that adds
// nothing of its own still describes the Workspace it was given.
func addAuthoringSelection(t *testing.T, root string, entries ...manifestEntry) {
	t.Helper()
	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := authoringSelectionManifest(string(content), entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
}

// authoringSelectionManifest returns the manifest with the language and the
// selections stated. It is separate from the file handling so the result can be
// checked without a Workspace on disk.
func authoringSelectionManifest(content string, entries []manifestEntry) (string, error) {
	if !hasLanguage(content) {
		content = strings.TrimRight(content, "\n") + "\nlanguages:\n  - tei.authoring/v1\n"
	}
	if !hasLanguage(content) {
		return "", &manifestShapeError{"the manifest states no language after the helper's edit"}
	}
	// The language may already be stated; adding it again would duplicate the
	// key and the loader refuses a manifest with two `languages:` entries.
	missing := make([]manifestEntry, 0, len(entries))
	for _, entry := range entries {
		switch {
		case entry.Operator == "" || entry.Implementation == "":
			return "", &manifestShapeError{"a selection needs both an operator and an implementation"}
		case selectionConflicts(content, entry):
			return "", &manifestShapeError{"the manifest already selects " + entry.Operator + " for another implementation"}
		case hasSelection(content, entry):
			continue
		}
		missing = append(missing, entry)
	}
	if len(missing) == 0 {
		return content, nil
	}
	var block strings.Builder
	if !strings.Contains(content, "implementations:") {
		block.WriteString("implementations:\n")
	}
	for _, entry := range missing {
		block.WriteString("  - operator: " + entry.Operator + "\n    use: " + entry.Implementation + "\n")
	}
	// An existing `implementations:` block keeps its list: the new entries are
	// appended to it rather than starting a second key.
	if strings.Contains(content, "implementations:") {
		return appendToImplementations(content, block.String()), nil
	}
	return strings.TrimRight(content, "\n") + "\n" + block.String(), nil
}

// hasLanguage reports whether the manifest states the authoring language.
func hasLanguage(content string) bool {
	return strings.Contains(content, "languages:")
}

// hasSelection reports whether the manifest already gives an operator that
// implementation.
func hasSelection(content string, entry manifestEntry) bool {
	needle := "  - operator: " + entry.Operator + "\n    use: " + entry.Implementation + "\n"
	return strings.Contains(content, needle)
}

// selectionConflicts reports whether the manifest selects the operator for a
// different implementation, which the helper refuses to overwrite.
func selectionConflicts(content string, entry manifestEntry) bool {
	const operator = "  - operator: "
	index := 0
	for {
		found := strings.Index(content[index:], operator+entry.Operator+"\n")
		if found < 0 {
			return false
		}
		start := index + found + len(operator) + len(entry.Operator) + 1
		const use = "    use: "
		if !strings.HasPrefix(content[start:], use) {
			index = start
			continue
		}
		rest := content[start+len(use):]
		line := rest
		if end := strings.IndexByte(rest, '\n'); end >= 0 {
			line = rest[:end]
		}
		if strings.TrimSpace(line) != entry.Implementation {
			return true
		}
		index = start
	}
}

// appendToImplementations adds entries to the manifest's existing
// `implementations:` block, which may be followed by another top-level key.
func appendToImplementations(content, entries string) string {
	index := strings.Index(content, "implementations:\n")
	if index < 0 {
		return content
	}
	body := index + len("implementations:\n")
	// The block ends at the next line that starts at column zero with a key
	// other than a list item.
	end := len(content)
	offset := body
	for offset < len(content) {
		lineEnd := strings.IndexByte(content[offset:], '\n')
		if lineEnd < 0 {
			break
		}
		next := offset + lineEnd + 1
		line := content[next:]
		if stop := strings.IndexByte(line, '\n'); stop >= 0 {
			line = line[:stop]
		}
		if len(line) != 0 && line[0] != ' ' && line[0] != '\t' {
			end = next
			break
		}
		offset = next
	}
	return content[:end] + entries + content[end:]
}

// manifestShapeError is a failure of the helper itself: the manifest is not the
// shape the helper expects, so the test must say so instead of editing it.
type manifestShapeError struct{ message string }

func (e *manifestShapeError) Error() string { return e.message }

// addManifestEntries is addAuthoringSelection over the manifest text a test
// already writes: the `languages:` block and the `- operator:` / `use:` lines are
// read from that text, so a test keeps stating what it adds while the helper
// decides what is already there.
func addManifestEntries(t *testing.T, root string, blocks ...string) {
	t.Helper()
	addAuthoringSelection(t, root, parseManifestEntries(strings.Join(blocks, "\n"))...)
}

// parseManifestEntries reads the operator selections from manifest-shaped text.
// Lines outside an `- operator:` pair are ignored, so the `languages:` block and
// an existing `implementations:` heading pass through.
func parseManifestEntries(text string) []manifestEntry {
	var entries []manifestEntry
	var operator string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "- operator:"):
			operator = strings.TrimSpace(strings.TrimPrefix(trimmed, "- operator:"))
		case strings.HasPrefix(trimmed, "use:") && operator != "":
			entries = append(entries, manifestEntry{
				Operator:       operator,
				Implementation: strings.TrimSpace(strings.TrimPrefix(trimmed, "use:")),
			})
			operator = ""
		}
	}
	return entries
}
