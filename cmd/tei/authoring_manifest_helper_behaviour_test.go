package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addAuthoringManifestSections is the one place that writes the language
// selection and the implementation entries into a copied manifest. The tests
// that call it cannot tell whether it kept its two duties: a manifest that
// already selects the language must not gain a second `languages:` section,
// and the entries a test asks for must land under a single `implementations:`
// section. The expectations below are written by hand over the manifest text,
// not derived from the helper, and they count sections and entries instead of
// comparing whole files so that the helper may change how it lays text out.

const (
	helperManifestWithoutLanguage = "workspace: tei_reference\nformatVersion: 1\nsources:\n  - semantic\n"
	helperManifestWithLanguage    = helperManifestWithoutLanguage + "languages:\n  - tei.authoring/v1\n"

	// A manifest whose last section is already `implementations:`, which is the
	// shape the helper documents as the one it supports.
	helperManifestWithImplementations = helperManifestWithLanguage + "implementations:\n  - operator: sales.existing\n    use: tei.number.non-negative\n"

	helperEntryWithHeader    = "implementations:\n  - operator: sales.op\n    use: tei.number.non-negative\n"
	helperEntryWithoutHeader = "  - operator: sales.op\n    use: tei.number.non-negative\n"
)

func helperWriteManifest(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tei.workspace.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func helperReadManifest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func helperExpectCount(t *testing.T, manifest, needle string, want int) {
	t.Helper()
	if n := strings.Count(manifest, needle); n != want {
		t.Fatalf("%q appears %d times, want %d:\n%s", needle, n, want, manifest)
	}
}

// One language section, whether or not the reference already had one.
func TestAddAuthoringManifestSectionsSelectsOneLanguage(t *testing.T) {
	for _, tc := range []struct{ name, manifest string }{
		{"the reference selects none", helperManifestWithoutLanguage},
		{"the reference already selects the language", helperManifestWithLanguage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := helperWriteManifest(t, tc.manifest)
			addAuthoringManifestSections(t, path, helperEntryWithHeader)
			got := helperReadManifest(t, path)
			helperExpectCount(t, got, "languages:", 1)
			helperExpectCount(t, got, "tei.authoring/v1", 1)
		})
	}
}

// One implementations section holding the entry the caller asked for, for
// either spelling of the argument (with or without the section header).
func TestAddAuthoringManifestSectionsAddsOneImplementationSection(t *testing.T) {
	for _, tc := range []struct{ name, manifest, sections string }{
		{"no language, with the header", helperManifestWithoutLanguage, helperEntryWithHeader},
		{"no language, without the header", helperManifestWithoutLanguage, helperEntryWithoutHeader},
		{"language selected, with the header", helperManifestWithLanguage, helperEntryWithHeader},
		{"language selected, without the header", helperManifestWithLanguage, helperEntryWithoutHeader},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := helperWriteManifest(t, tc.manifest)
			addAuthoringManifestSections(t, path, tc.sections)
			got := helperReadManifest(t, path)
			helperExpectCount(t, got, "implementations:", 1)
			helperExpectCount(t, got, "- operator: sales.op", 1)
		})
	}
}

// When the manifest already ends with an `implementations:` section, the new
// entry joins it: the section is not duplicated and the existing entry stays.
func TestAddAuthoringManifestSectionsExtendsExistingImplementations(t *testing.T) {
	path := helperWriteManifest(t, helperManifestWithImplementations)
	addAuthoringManifestSections(t, path, helperEntryWithHeader)
	got := helperReadManifest(t, path)
	helperExpectCount(t, got, "languages:", 1)
	helperExpectCount(t, got, "implementations:", 1)
	helperExpectCount(t, got, "- operator: sales.existing", 1)
	helperExpectCount(t, got, "- operator: sales.op", 1)
	// The new entry comes after the section header it joins.
	if strings.Index(got, "- operator: sales.op") < strings.Index(got, "implementations:") {
		t.Fatalf("the new entry sits before the implementations header:\n%s", got)
	}
}

// A manifest that does not end with a newline still gets a well-formed
// section: the helper must not glue the new section onto the last line.
func TestAddAuthoringManifestSectionsHandlesMissingFinalNewline(t *testing.T) {
	path := helperWriteManifest(t, strings.TrimSuffix(helperManifestWithoutLanguage, "\n"))
	addAuthoringManifestSections(t, path, helperEntryWithHeader)
	got := helperReadManifest(t, path)
	helperExpectCount(t, got, "languages:", 1)
	helperExpectCount(t, got, "implementations:", 1)
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "semantic") && strings.Contains(line, ":") {
			t.Fatalf("a section header was glued onto the last source line %q:\n%s", line, got)
		}
	}
}

// When the reference has an implementations section but no language yet, the
// new entry must stay under the implementations header: the language line goes
// after it, not between the header and the entry.
func TestAddAuthoringManifestSectionsKeepsEntriesUnderTheirHeaderWhenLanguageIsAdded(t *testing.T) {
	manifest := helperManifestWithoutLanguage + "implementations:\n  - operator: sales.existing\n    use: tei.number.non-negative\n"
	path := helperWriteManifest(t, manifest)
	addAuthoringManifestSections(t, path, helperEntryWithHeader)
	got := helperReadManifest(t, path)
	helperExpectCount(t, got, "languages:", 1)
	helperExpectCount(t, got, "implementations:", 1)
	impl, lang := strings.Index(got, "implementations:"), strings.Index(got, "languages:")
	newEntry := strings.Index(got, "- operator: sales.op")
	if newEntry < impl || newEntry > lang {
		t.Fatalf("the new entry (at %d) is not between the implementations header (%d) and the language line (%d):\n%s", newEntry, impl, lang, got)
	}
}

// A CRLF checkout of the manifest is edited the same way as an LF one.
func TestAddAuthoringManifestSectionsAcceptsCRLFManifest(t *testing.T) {
	crlf := strings.ReplaceAll(helperManifestWithLanguage, "\n", "\r\n")
	path := helperWriteManifest(t, crlf)
	addAuthoringManifestSections(t, path, helperEntryWithHeader)
	got := helperReadManifest(t, path)
	helperExpectCount(t, got, "languages:", 1)
	helperExpectCount(t, got, "implementations:", 1)
}

// The shape check names the assumption a manifest breaks. It is a plain
// function, so the failing shapes can be asserted without a failing test.
func TestCheckAuthoringManifestShape(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest string
		wantErr  string // empty means the manifest is accepted
	}{
		{"no language, no implementations", helperManifestWithoutLanguage, ""},
		{"authoring language only", helperManifestWithLanguage, ""},
		{"implementations is the last section", helperManifestWithImplementations, ""},
		{"language listed before implementations", helperManifestWithLanguage + "implementations:\n  - operator: a\n", ""},
		{"authoring among other languages", helperManifestWithoutLanguage + "languages:\n  - other/v1\n  - tei.authoring/v1\n", ""},
		{"a comment after implementations does not start a section", helperManifestWithLanguage + "implementations:\n  - operator: a\n# note\n", ""},
		{"the word in a comment is not a section", "# languages: later\n" + helperManifestWithoutLanguage, ""},
		{"implementations is followed by another section", helperManifestWithoutLanguage + "implementations:\n  - operator: a\nprocedures:\n  - p\n", "not the last section"},
		{"language listed after implementations: an appended entry would land under it", helperManifestWithoutLanguage + "implementations:\n  - operator: a\nlanguages:\n  - tei.authoring/v1\n", "not the last section"},
		{"only another language is selected", helperManifestWithoutLanguage + "languages:\n  - other/v1\n", "not tei.authoring/v1"},
		{"an empty language section", helperManifestWithoutLanguage + "languages:\n", "not tei.authoring/v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkAuthoringManifestShape(tc.manifest)
			switch {
			case tc.wantErr == "" && err != nil:
				t.Fatalf("the manifest is rejected: %v\n%s", err, tc.manifest)
			case tc.wantErr != "" && err == nil:
				t.Fatalf("the manifest is accepted, want an error containing %q:\n%s", tc.wantErr, tc.manifest)
			case tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr):
				t.Fatalf("error %q does not contain %q", err, tc.wantErr)
			}
		})
	}
}
