package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The reference Workspace is copied by many real-database tests, and each of
// them has to state two things: which authoring language reads its own
// `.tei.md` document, and which shipped implementation answers the operator
// that document declares.
//
// Those two statements used to be appended as one block, and every test
// asserted that the reference Workspace did not already state them:
//
//	if strings.Contains(string(content), "languages:") {
//		t.Fatal("the reference Workspace already selects a language")
//	}
//
// That assertion is why the reference Workspace could not declare its own
// language: adding `languages:` there turned the copy's append into a duplicate
// key, and the manifest reader refuses a key stated twice. The tests were
// holding the reference still rather than describing the change they make.
//
// This helper states the selections against whatever the copied manifest
// already says. It is idempotent by section: a section the manifest already
// has is extended where it is, and a section it lacks is appended. A test then
// reads the same whether the reference declares its own language or leaves it
// to the test.
//
// It changes one file of the copy and nothing else. It is not a Workspace
// writer: it knows the shape of the manifest, and it refuses anything it does
// not recognise rather than guessing.

// operatorSelection is one `implementations:` entry: the operator the copy
// declares and the shipped implementation that answers it.
type operatorSelection struct {
	Operator       string
	Implementation string
}

// selectAuthoringForTest states the authoring language and the operator
// selections in the copy's manifest.
func selectAuthoringForTest(t *testing.T, root string, selections ...operatorSelection) {
	t.Helper()
	manifest := filepath.Join(root, "tei.workspace.yaml")
	content, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("read the copied Workspace manifest: %v", err)
	}
	updated := stateAuthoringSelections(t, string(content), selections)
	if err := os.WriteFile(manifest, []byte(updated), 0o644); err != nil {
		t.Fatalf("write the copied Workspace manifest: %v", err)
	}
}

// selectOnlyImplementationForTest is the one-selection form, which is what most
// tests need.
func selectOnlyImplementationForTest(t *testing.T, root, operator, implementation string) {
	t.Helper()
	selectAuthoringForTest(t, root, operatorSelection{Operator: operator, Implementation: implementation})
}

// authoringLanguageLine is the one language this repository's documents are
// written in. The helper takes no language argument because stating another one
// would be a different change, not a variation of this one.
const authoringLanguageLine = "  - tei.authoring/v1"

// stateAuthoringSelections returns the manifest with the language selection and
// the operator selections stated, extending the sections it already has.
func stateAuthoringSelections(t *testing.T, manifest string, selections []operatorSelection) string {
	t.Helper()
	lines := strings.Split(manifest, "\n")

	language := sectionHeaderIndex(lines, "languages")
	if language < 0 {
		lines = appendTrimmedBlank(lines)
		lines = append(lines, "languages:", authoringLanguageLine)
	} else if !sectionHolds(lines, language, authoringLanguageLine) {
		lines = insertAt(lines, sectionEnd(lines, language), authoringLanguageLine)
	}

	if len(selections) > 0 {
		implementations := sectionHeaderIndex(lines, "implementations")
		// Only the selections the manifest does not already state. An operator
		// stated twice would leave two entries for one operator, and a caller
		// has no way to say which of them wins.
		var entries []string
		for _, selection := range selections {
			if implementations >= 0 && sectionHolds(lines, implementations, implementationEntryLines(selection)[0]) {
				continue
			}
			entries = append(entries, implementationEntryLines(selection)...)
		}
		if len(entries) > 0 {
			if implementations < 0 {
				lines = appendTrimmedBlank(lines)
				lines = append(lines, "implementations:")
				lines = append(lines, entries...)
			} else {
				lines = insertAt(lines, sectionEnd(lines, implementations), entries...)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// implementationEntryLines is two `implementations:` entry lines: the operator
// on the list line, the implementation indented under it.
func implementationEntryLines(selection operatorSelection) []string {
	return []string{
		"  - operator: " + selection.Operator,
		"    use: " + selection.Implementation,
	}
}

// sectionHeaderIndex returns the index of the top-level key line `key:`, or -1.
func sectionHeaderIndex(lines []string, key string) int {
	for i, line := range lines {
		if line == key+":" {
			return i
		}
	}
	return -1
}

// sectionHolds reports whether the section starting at header already states
// the given line.
func sectionHolds(lines []string, header int, wanted string) bool {
	for i := header + 1; i < sectionEnd(lines, header); i++ {
		if strings.TrimSpace(lines[i]) == strings.TrimSpace(wanted) {
			return true
		}
	}
	return false
}

// sectionEnd returns the index just past the section's last non-blank line.
func sectionEnd(lines []string, header int) int {
	end := header + 1
	for i := header + 1; i < len(lines); i++ {
		if lines[i] == "" {
			continue
		}
		if isTopLevelKey(lines[i]) {
			break
		}
		end = i + 1
	}
	return end
}

// isTopLevelKey reports whether the line opens a new section: a key at column
// zero. An indented line or a list item belongs to the section above it.
func isTopLevelKey(line string) bool {
	if line == "" || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "-") || strings.HasPrefix(line, "#") {
		return false
	}
	return strings.HasSuffix(strings.TrimRight(line, " "), ":")
}

// insertAt returns the lines with additions placed at index at.
func insertAt(lines []string, at int, additions ...string) []string {
	out := make([]string, 0, len(lines)+len(additions))
	out = append(out, lines[:at]...)
	out = append(out, additions...)
	out = append(out, lines[at:]...)
	return out
}

// appendTrimmedBlank returns the lines without trailing blank lines, so a
// section appended after them starts on a line of its own.
func appendTrimmedBlank(lines []string) []string {
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
