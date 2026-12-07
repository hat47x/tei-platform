package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The three templates `tei init` writes are the same bytes templates/<name>/
// ships in the repository. A template that validates in the repository but not
// through `tei init` — or the reverse — would hand the first failure to the
// person least able to diagnose it (#6612 C). initTemplateMatchesShippedFiles
// is the control that keeps the embedded copy from drifting away from the
// shipped one; TestInitWritesAndValidates is the other direction.
func initTemplateMatchesShippedFiles(t *testing.T) {
	repoTemplates := filepath.Join("..", "..", "templates")
	for _, name := range workspaceTemplateNames() {
		embedded := workspaceTemplates[name]
		if len(embedded) == 0 {
			t.Fatalf("template %q is named in workspaceTemplateNames but has no files", name)
		}
		for _, file := range embedded {
			shipped, err := os.ReadFile(filepath.Join(repoTemplates, name, filepath.FromSlash(file.Path)))
			if err != nil {
				t.Fatalf("template %s ships %s but the repository does not: %v", name, file.Path, err)
			}
			if string(shipped) != file.Content {
				t.Errorf("template %s file %s differs from the shipped bytes:\nembedded: %q\nshipped:  %q",
					name, file.Path, file.Content, string(shipped))
			}
		}
		// The other direction: the shipped directory must not hold a file the
		// embedded copy forgot. A file added to templates/ without updating
		// the map would make `tei init` write an incomplete workspace.
		shippedDir := filepath.Join(repoTemplates, name)
		entries := map[string]bool{}
		for _, file := range embedded {
			entries[file.Path] = true
		}
		found := 0
		err := filepath.Walk(shippedDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || filepath.Base(path) == "README.md" {
				return nil
			}
			rel, err := filepath.Rel(shippedDir, path)
			if err != nil {
				return err
			}
			found++
			if !entries[filepath.ToSlash(rel)] {
				t.Errorf("templates/%s ships %s but the embedded copy does not write it", name, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if found != len(embedded) {
			t.Errorf("template %s: repository ships %d files, embedded copy writes %d", name, found, len(embedded))
		}
	}
}

// TestInitRefusesAnExistingDirectory pins the refusal that keeps a first
// `tei init` from merging into someone's project: the command writes only into
// a directory that does not exist yet.
func TestInitRefusesAnExistingDirectory(t *testing.T) {
	existing := t.TempDir()
	err := runInitCommand([]string{"-template", "minimal", "-out", existing}, os.Stdout)
	if err == nil {
		t.Fatal("init accepted an existing directory")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("the refusal does not name the problem: %v", err)
	}
	entries, err := os.ReadDir(existing)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("init wrote into the existing directory: %d entries", len(entries))
	}
}

// TestInitRefusesAnUnknownTemplate keeps the template names honest: a typo must
// name the known templates rather than write a partial workspace.
func TestInitRefusesAnUnknownTemplate(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	err := runInitCommand([]string{"-template", "minmal", "-out", out}, os.Stdout)
	if err == nil {
		t.Fatal("init accepted an unknown template")
	}
	for _, known := range workspaceTemplateNames() {
		if !strings.Contains(err.Error(), known) {
			t.Errorf("the refusal does not name known template %q: %v", known, err)
		}
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("init wrote files for an unknown template: %v", statErr)
	}
}
