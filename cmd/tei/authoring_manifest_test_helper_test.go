package main

import (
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
func addAuthoringManifestSections(t *testing.T, manifestPath, sections string) {
	t.Helper()
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	current := string(content)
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

	if !strings.Contains(current, "languages:") {
		current += languageLine
	}
	if strings.Contains(current, "implementations:") {
		// Append the entries after the existing section's lines. The section
		// runs to the end of the manifest here, which is what every caller
		// writes: a copy of the reference manifest with nothing after it.
		current += entries
	} else {
		current += implementationsHeader + entries
	}
	if err := os.WriteFile(manifestPath, []byte(current), 0o644); err != nil {
		t.Fatal(err)
	}
}
