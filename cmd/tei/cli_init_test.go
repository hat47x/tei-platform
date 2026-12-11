package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The three templates `tei init` writes are the files templates/<name>/ ships
// in the repository. `tei init` writes the embedded copy, so this test compares
// the written tree with the shipped directory in both directions: every shipped
// file must be written with the same bytes, and init must not write a file the
// directory does not have. A template that validates in the repository but not
// through `tei init` — or the reverse — would hand the first failure to the
// person least able to diagnose it (#6612 C).
func TestInitWritesTheShippedTemplateBytes(t *testing.T) {
	templatesRoot := filepath.Join("..", "..", "templates")
	for _, name := range workspaceTemplateNames() {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "ws")
			if err := runInitCommand([]string{"-template", name, "-out", out}, os.Stdout); err != nil {
				t.Fatalf("init: %v", err)
			}
			shippedDir := filepath.Join(templatesRoot, name)
			shipped := readTemplateTree(t, shippedDir, "README.md")
			written := readTemplateTree(t, out, "")
			if len(shipped) == 0 {
				t.Fatalf("templates/%s ships no files", name)
			}
			for rel, want := range shipped {
				got, ok := written[rel]
				if !ok {
					t.Errorf("init did not write %s/%s, which templates/%s ships", name, rel, name)
					continue
				}
				if !bytes.Equal(got, want) {
					t.Errorf("%s/%s bytes differ from templates/%s", name, rel, name)
				}
			}
			for rel := range written {
				if _, ok := shipped[rel]; !ok {
					t.Errorf("init wrote %s/%s, which templates/%s does not ship", name, rel, name)
				}
			}
		})
	}
}

// readTemplateTree reads every regular file under root into a map keyed by
// slash-separated relative path. A non-empty skip removes that basename
// wherever it appears.
func readTemplateTree(t *testing.T, root, skip string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || (skip != "" && filepath.Base(path) == skip) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = content
		return nil
	})
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	return files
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

func TestInitRefusesExtraArgumentsBeforeWriting(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new")
	err := runInitCommand([]string{"-out", out, "unexpected"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "unexpected positional argument") {
		t.Fatalf("init did not refuse the extra argument: %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("init created the output directory: %v", err)
	}
}

func TestConcurrentInitOnlyCreatesOneTemplate(t *testing.T) {
	out := filepath.Join(t.TempDir(), "new parent", "workspace with spaces")
	type result struct {
		name string
		err  error
	}
	names := workspaceTemplateNames()
	start := make(chan struct{})
	results := make(chan result, len(names))
	for _, name := range names {
		go func(name string) {
			<-start
			err := runInitCommand([]string{"-template", name, "-out", out}, &bytes.Buffer{})
			results <- result{name, err}
		}(name)
	}
	close(start)
	var winner string
	for range names {
		got := <-results
		if got.err == nil {
			if winner != "" {
				t.Fatalf("both %s and %s reported success", winner, got.name)
			}
			winner = got.name
		} else if !strings.Contains(got.err.Error(), "already exists") {
			t.Fatalf("unexpected failure of %s: %v", got.name, got.err)
		}
	}
	if winner == "" {
		t.Fatal("no init succeeded")
	}
	want := readTemplateTree(t, filepath.Join("..", "..", "templates", winner), "README.md")
	got := readTemplateTree(t, out, "")
	if len(want) != len(got) {
		t.Fatalf("mixed template: wrote %d files, want %d", len(got), len(want))
	}
	for path, content := range want {
		actual, ok := got[path]
		if !ok || !bytes.Equal(content, actual) {
			t.Errorf("winning template file %s was missing or overwritten", path)
		}
	}
}

func TestInitDoesNotOverwriteAnExistingFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "tei.workspace.yaml")
	sentinel := []byte("existing user content\n")
	if err := os.WriteFile(path, sentinel, 0o644); err != nil {
		t.Fatal(err)
	}
	err := runInitCommand([]string{"-out", root}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("init accepted an existing directory")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, sentinel) {
		t.Fatalf("existing file changed: %q, %v", after, err)
	}
}
