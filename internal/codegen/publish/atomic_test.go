package publish_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
)

// The atomic publish writes the same three-part generation as Publish, and
// reports the same difference. What differs is that the whole set is prepared
// before the published directory is touched.
func TestPublishAtomicallyWritesTheSameGeneration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	out, err := publish.PublishAtomically(dir, generation(t, map[string]string{
		"main.go":   "package main\n\nfunc main() {}\n",
		"result.go": "package main\n\ntype Result string\n",
	}, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("PublishAtomically: %v", err)
	}
	if !out.Diff.Empty() || out.ReplacedEdited {
		t.Fatalf("a first atomic publish reported a change: %+v", out)
	}
	for _, name := range []string{"main.go", "result.go", publish.ManifestName, publish.InputRecordName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s was not written: %v", name, err)
		}
	}
	manifest, input, exists, err := publish.ReadPrevious(dir)
	if err != nil || !exists {
		t.Fatalf("ReadPrevious: %v exists=%v", err, exists)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	want, err := input.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Input != want {
		t.Fatalf("manifest input %q, want %q", manifest.Input, want)
	}
}

// Republishing atomically reports the difference and replaces the whole
// directory, so no stale member survives.
func TestPublishAtomicallyReplacesTheWholeDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	first := map[string]string{
		"main.go":     "package main\n",
		"old_rule.go": "package main\n",
	}
	if _, err := publish.PublishAtomically(dir, generation(t, first, "sales.order_line.quantity_positive")); err != nil {
		t.Fatal(err)
	}
	second := map[string]string{"main.go": "package main\n"}
	out, err := publish.PublishAtomically(dir, generation(t, second, "sales.order_line.quantity_positive"))
	if err != nil {
		t.Fatalf("an atomic republish failed: %v", err)
	}
	if len(out.Diff.Removed) != 1 || out.Diff.Removed[0] != "old_rule.go" {
		t.Fatalf("removed members %v", out.Diff.Removed)
	}
	// Unlike Publish, the retired member is gone: the whole set was replaced.
	if _, err := os.Stat(filepath.Join(dir, "old_rule.go")); !os.IsNotExist(err) {
		t.Fatal("an atomic publish kept the retired member")
	}
}

// The refusals of Publish still hold: a generation whose published members
// were edited is not replaced without Replace.
func TestPublishAtomicallyRefusesAnEditedGeneration(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if _, err := publish.PublishAtomically(dir, generation(t, map[string]string{
		"main.go": "package main\n",
	}, "sales.order_line.quantity_positive")); err != nil {
		t.Fatal(err)
	}
	const edited = "package main\n\n// edited\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := publish.PublishAtomically(dir, generation(t, map[string]string{
		"main.go": "package main\n",
	}, "sales.order_line.quantity_positive"))
	if err == nil || !errors.Is(err, publish.ErrEdited) {
		t.Fatalf("an edited generation was replaced: %v", err)
	}
	if kept, err := os.ReadFile(filepath.Join(dir, "main.go")); err != nil || string(kept) != edited {
		t.Fatalf("the refusal changed the file: %q, %v", kept, err)
	}
	gen := generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive")
	gen.Replace = true
	if _, err := publish.PublishAtomically(dir, gen); err != nil {
		t.Fatalf("Replace did not overwrite: %v", err)
	}
}

// A directory that holds no manifest is not adopted by an atomic publish
// either.
func TestPublishAtomicallyRefusesAnUnownedDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "someone-elses")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := publish.PublishAtomically(dir, generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive"))
	if err == nil || !errors.Is(err, publish.ErrUnowned) {
		t.Fatalf("an unowned directory was written: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "notes.txt")); err != nil || string(got) != "mine\n" {
		t.Fatalf("the refusal changed the directory: %q, %v", got, err)
	}
}

// A staging directory left behind by a failed publish is recognisable, so a
// reader listing the parent directory can skip it.
func TestStagingDirectoriesAreRecognisable(t *testing.T) {
	if !publish.IsStagingDirectory(filepath.Join("parent", publish.StagingDirectoryPrefix+"123")) {
		t.Fatal("a staging directory was not recognised")
	}
	if publish.IsStagingDirectory("parent/app") {
		t.Fatal("an ordinary directory was taken for a staging one")
	}
}

// A failed atomic publish leaves no staging directory behind.
func TestAFailedAtomicPublishLeavesNoStagingDirectory(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "app")
	gen := generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive")
	gen.Files = append(gen.Files, record.FileContent{Path: publish.ManifestName, Content: []byte("x")})
	if _, err := publish.PublishAtomically(dir, gen); err == nil {
		t.Fatal("a generation naming the record file was published")
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if publish.IsStagingDirectory(entry.Name()) {
			t.Fatalf("a failed publish left %s behind", entry.Name())
		}
	}
	_ = strings.TrimSpace("")
}
