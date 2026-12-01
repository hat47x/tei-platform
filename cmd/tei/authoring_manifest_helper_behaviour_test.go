package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The helper is the one place that writes the language selection and the
// implementation entries into a copied manifest. It has two duties, and the
// tests that call it cannot tell whether it kept them: a manifest that already
// selects the language must not gain a second `languages:` section, and the
// entries a test asks for must land under one `implementations:` section.
// These expectations are stated over the manifest text, which is what the
// workspace loader reads.

func writeManifest(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tei.workspace.yaml")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func readManifest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

const manifestWithoutLanguage = "workspace: tei_reference\nformatVersion: 1\nsources:\n  - semantic\n"

const manifestWithLanguage = "workspace: tei_reference\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

// One language section, whether or not the reference already had one.
func TestAddAuthoringManifestSectionsSelectsOneLanguage(t *testing.T) {
	for _, tc := range []struct{ name, manifest string }{
		{"the reference selects none", manifestWithoutLanguage},
		{"the reference already selects the language", manifestWithLanguage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, tc.manifest)
			addAuthoringManifestSections(t, path, "implementations:\n  - operator: sales.op\n    use: tei.number.non-negative\n")
			got := readManifest(t, path)
			if n := strings.Count(got, "languages:"); n != 1 {
				t.Fatalf("the manifest carries %d languages sections, want 1:\n%s", n, got)
			}
			if n := strings.Count(got, "tei.authoring/v1"); n != 1 {
				t.Fatalf("the language value appears %d times, want 1:\n%s", n, got)
			}
		})
	}
}

// One implementations section, and the entry the caller asked for.
func TestAddAuthoringManifestSectionsAddsOneImplementationSection(t *testing.T) {
	for _, tc := range []struct{ name, manifest string }{
		{"the reference selects no language", manifestWithoutLanguage},
		{"the reference already selects the language", manifestWithLanguage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, tc.manifest)
			addAuthoringManifestSections(t, path, "implementations:\n  - operator: sales.op\n    use: tei.number.non-negative\n")
			got := readManifest(t, path)
			if n := strings.Count(got, "implementations:"); n != 1 {
				t.Fatalf("the manifest carries %d implementations sections, want 1:\n%s", n, got)
			}
			if n := strings.Count(got, "- operator: sales.op"); n != 1 {
				t.Fatalf("the entry appears %d times, want 1:\n%s", n, got)
			}
		})
	}
}

// The caller may pass the whole block or only the entries; both spellings the
// conversion left behind must produce one section.
func TestAddAuthoringManifestSectionsAcceptsBothSpellings(t *testing.T) {
	for _, tc := range []struct{ name, sections string }{
		{"with the header", "implementations:\n  - operator: sales.op\n    use: tei.number.non-negative\n"},
		{"without the header", "  - operator: sales.op\n    use: tei.number.non-negative\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeManifest(t, manifestWithoutLanguage)
			addAuthoringManifestSections(t, path, tc.sections)
			got := readManifest(t, path)
			if n := strings.Count(got, "implementations:"); n != 1 {
				t.Fatalf("the manifest carries %d implementations sections, want 1:\n%s", n, got)
			}
			if n := strings.Count(got, "- operator: sales.op"); n != 1 {
				t.Fatalf("the entry appears %d times, want 1:\n%s", n, got)
			}
		})
	}
}

// The language section has to come before the implementations section, because
// the loader reads the manifest top to bottom.
func TestAddAuthoringManifestSectionsOrdersTheSections(t *testing.T) {
	path := writeManifest(t, manifestWithoutLanguage)
	addAuthoringManifestSections(t, path, "- operator: sales.op\n    use: tei.number.non-negative\n")
	got := readManifest(t, path)
	lang, impl := strings.Index(got, "languages:"), strings.Index(got, "implementations:")
	if lang < 0 || impl < 0 || lang > impl {
		t.Fatalf("languages at %d, implementations at %d: the sections are out of order:\n%s", lang, impl, got)
	}
}
