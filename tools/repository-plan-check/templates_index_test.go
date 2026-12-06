package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templates/README.md states that every template validates with `tei validate`,
// and that the check in this test keeps that true. A template is what a reader
// copies before they understand the format, so a broken one hands the first
// failure to the person least able to diagnose it.
//
// The check only requires that each template directory has a
// tei.workspace.yaml and a README.md. Whether the declarations validate is
// covered by cmd/tei's template test, which runs the real Loader; a plan-check
// package cannot import internal/workspace without making the index check
// depend on the product it indexes.
func templateDirectoriesMissing(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if _, err := os.Stat(filepath.Join(dir, "tei.workspace.yaml")); err != nil {
			missing = append(missing, entry.Name()+"/tei.workspace.yaml")
		}
		if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
			missing = append(missing, entry.Name()+"/README.md")
		}
	}
	return missing, nil
}

func TestEveryTemplateHasAManifestAndReadme(t *testing.T) {
	missing, err := templateDirectoriesMissing(filepath.Join("..", "..", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("templates/ の構成が欠けている:\n%s", strings.Join(missing, "\n"))
	}
}

// The check has to fail when a template is missing its manifest, otherwise it
// cannot keep the statement above true.
func TestTemplateCheckDetectsAMissingManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "with-manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "with-manifest", "tei.workspace.yaml"), []byte("workspace: t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "with-manifest", "README.md"), []byte("# t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "without-manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "without-manifest", "README.md"), []byte("# t\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing, err := templateDirectoriesMissing(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "without-manifest/tei.workspace.yaml" {
		t.Fatalf("a template without a manifest was not reported: %v", missing)
	}
}

// templates/README.md states that its table lists every template. An index that
// states "every" drifts unless something checks it, which is how plan/, tools/,
// examples/ and skills/ each lost entries before their indexes were checked.
func TestTemplatesReadmeMentionsEveryTemplate(t *testing.T) {
	problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("templates/README.md が載せていないテンプレートがある:\n%s", strings.Join(problems, "\n"))
	}
}
