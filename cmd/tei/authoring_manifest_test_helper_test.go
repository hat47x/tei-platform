package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// addAuthoringManifestSections adds an authoring language selection and the
// implementation selections a copied Workspace needs.
//
// A test used to append `languages: - tei.authoring/v1` to a copy of the
// reference Workspace and fail if the reference already had one. The reference
// Workspace now selects the authoring language itself (its typed-predicate
// examples are authored as `*.tei.md`), so an unconditional append is a
// duplicate section and the copy no longer loads. This helper states what the
// copy needs without assuming the reference has none: the language line is
// added only when the manifest has no `languages:` section, and the entries go
// under the existing `implementations:` section when there is one, so the
// manifest never carries two of either.
//
// The helper appends at the end of the manifest, so it only supports the shape
// every caller writes: `implementations:` is the last section, and a manifest
// that selects languages selects the authoring one. A manifest that breaks
// either assumption fails the test with a message that names the assumption,
// instead of producing a copy the loader rejects for an unrelated-looking
// reason (see checkAuthoringManifestShape).
func addAuthoringManifestSections(t *testing.T, manifestPath, sections string) {
	t.Helper()
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	// A CRLF checkout must not hide a section header from the line matching.
	current := strings.ReplaceAll(string(content), "\r\n", "\n")
	if err := checkAuthoringManifestShape(current); err != nil {
		t.Fatalf("%s: %v", manifestPath, err)
	}
	if !strings.HasSuffix(current, "\n") {
		current += "\n"
	}

	const languageLine = "languages:\n  - tei.authoring/v1\n"
	const implementationsHeader = "implementations:\n"

	// Split what the caller asked for into the language line and the entries.
	entries := sections
	if at := strings.Index(entries, languageLine); at >= 0 {
		entries = entries[:at] + entries[at+len(languageLine):]
	}
	entries = strings.TrimPrefix(entries, implementationsHeader)

	lines := strings.Split(strings.TrimSuffix(current, "\n"), "\n")
	hasLanguages := manifestSectionStart(lines, "languages") >= 0
	if manifestSectionStart(lines, "implementations") >= 0 {
		// The section is the last one (checked above), so the entries go at the
		// end. They are added before any language line so that they stay under
		// the implementations header.
		current += entries
		if !hasLanguages {
			current += languageLine
		}
	} else {
		if !hasLanguages {
			current += languageLine
		}
		current += implementationsHeader + entries
	}
	if err := os.WriteFile(manifestPath, []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
}

// isManifestTopLevelKey reports whether the line starts a top-level section:
// it is not blank, not indented, and not a comment.
func isManifestTopLevelKey(line string) bool {
	return line != "" && line[0] != ' ' && line[0] != '\t' && line[0] != '#'
}

// manifestSectionStart returns the index of the line that opens the top-level
// section called name, or -1. Only a line that is exactly `name:` counts, so a
// comment or a value that mentions the word is not mistaken for the section.
func manifestSectionStart(lines []string, name string) int {
	for i, line := range lines {
		if line == name+":" {
			return i
		}
	}
	return -1
}

// manifestSectionEnd returns the index one past the last line of the section
// that opens at start: the next top-level key, or the end of the manifest.
func manifestSectionEnd(lines []string, start int) int {
	for i := start + 1; i < len(lines); i++ {
		if isManifestTopLevelKey(lines[i]) {
			return i
		}
	}
	return len(lines)
}

// checkAuthoringManifestShape states the two assumptions addAuthoringManifestSections
// makes about the manifest it edits. It returns nil when both hold.
func checkAuthoringManifestShape(manifest string) error {
	lines := strings.Split(strings.TrimSuffix(manifest, "\n"), "\n")

	if start := manifestSectionStart(lines, "implementations"); start >= 0 {
		if end := manifestSectionEnd(lines, start); end < len(lines) {
			return fmt.Errorf("`implementations:` is not the last section (line %d starts another one: %q); the helper appends entries at the end of the manifest", end+1, lines[end])
		}
	}

	if start := manifestSectionStart(lines, "languages"); start >= 0 {
		var selected []string
		for _, line := range lines[start+1 : manifestSectionEnd(lines, start)] {
			item := strings.TrimSpace(line)
			if !strings.HasPrefix(item, "- ") {
				continue
			}
			selected = append(selected, strings.TrimSpace(strings.TrimPrefix(item, "- ")))
		}
		hasAuthoring := false
		for _, s := range selected {
			if s == "tei.authoring/v1" {
				hasAuthoring = true
			}
		}
		if !hasAuthoring {
			return fmt.Errorf("`languages:` selects %v but not tei.authoring/v1; the helper does not rewrite an existing language selection", selected)
		}
	}
	return nil
}
