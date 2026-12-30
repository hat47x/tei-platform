package artifact

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func dirBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			files[entry.Name()+"/"] = ""
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(raw)
	}
	return files
}

// #2604: whichever move of the switch fails, the previous set and a file the
// publisher did not write stay byte for byte, and no temporary directory stays.
func TestPublishStageRestoresThePreviousSetWhenAMoveFails(t *testing.T) {
	defer func() { renameFile = os.Rename }()
	write := func(dir string, files map[string]string) {
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	previous := map[string]string{"manifest.json": "R1", "a.md": "R1", "b.md": "R1", "evidence.json": `{"output":{"files":[{"path":"a.md"},{"path":"b.md"}]}}`, "notes.txt": "mine"}
	next := map[string]string{"manifest.json": "R2", "a.md": "R2", "evidence.json": "R2"}

	// 4 files move aside (notes.txt is not the publisher's), then 3 move in.
	for failAt := 1; failAt <= 7; failAt++ {
		outDir := t.TempDir()
		write(outDir, previous)
		stage := t.TempDir()
		write(stage, next)

		calls := 0
		injected := errors.New("injected")
		renameFile = func(from, to string) error {
			if calls++; calls == failAt {
				return injected
			}
			return os.Rename(from, to)
		}
		if err := PublishStage(stage, outDir); !errors.Is(err, injected) {
			t.Fatalf("move %d: expected the injected failure, got %v", failAt, err)
		}
		if got := dirBytes(t, outDir); !reflect.DeepEqual(got, previous) {
			t.Fatalf("move %d: the previous set changed: %v", failAt, got)
		}
	}
	// Success removes what the previous set listed and no longer has, only that.
	renameFile = os.Rename
	outDir, stage := t.TempDir(), t.TempDir()
	write(outDir, previous)
	write(stage, next)
	if err := PublishStage(stage, outDir); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"manifest.json": "R2", "a.md": "R2", "evidence.json": "R2", "notes.txt": "mine"}
	if got := dirBytes(t, outDir); !reflect.DeepEqual(got, want) {
		t.Fatalf("after publication: %v", got)
	}

	// A directory where a file is to go is not the publisher's to delete.
	outDir, stage = t.TempDir(), t.TempDir()
	write(stage, next)
	if err := os.Mkdir(filepath.Join(outDir, "a.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := PublishStage(stage, outDir); err == nil {
		t.Fatal("expected the directory to refuse the publication")
	}
	if got := dirBytes(t, outDir); !reflect.DeepEqual(got, map[string]string{"a.md/": ""}) {
		t.Fatalf("after refusal: %v", got)
	}
}
