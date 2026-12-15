package publish_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
)

// A first-time caller that creates the output directory before running the
// command meets this refusal. The message must say what to do about it: use a
// directory that does not exist yet, or one with valid records from a
// previous generation. Naming only the missing file leaves the caller guessing which of
// the two situations it is in.
func TestTheUnownedRefusalNamesItsRemedy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wantNotes bool
		create    func(t *testing.T, dir string)
	}{
		{"a directory the caller created beforehand", false, func(t *testing.T, dir string) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"a directory holding a file of the caller's own", true, func(t *testing.T, dir string) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "out")
			tc.create(t, dir)
			_, err := publish.Publish(dir, generation(t, map[string]string{"main.go": "package main\n"}, "sales.order_line.quantity_positive"))
			if err == nil || !errors.Is(err, publish.ErrUnowned) {
				t.Fatalf("an unowned directory was written: %v", err)
			}
			message := err.Error()
			for _, want := range []string{
				"does not exist yet",
				"valid records from a previous generation",
				publish.ManifestName,
				"do not create a manifest by hand",
			} {
				if !strings.Contains(message, want) {
					t.Fatalf("the refusal does not name the remedy %q: %s", want, message)
				}
			}
			// Check the whole directory, not only the absence of main.go:
			// deleting the caller's file or adding a manifest is also a change.
			entries, readErr := os.ReadDir(dir)
			if readErr != nil {
				t.Fatalf("the refusal removed or made the directory unreadable: %v", readErr)
			}
			if !tc.wantNotes {
				if len(entries) != 0 {
					t.Fatalf("the refusal changed the empty directory: %v", entries)
				}
				return
			}
			if len(entries) != 1 || entries[0].Name() != "notes.txt" || !entries[0].Type().IsRegular() {
				t.Fatalf("the refusal changed the caller's directory entries: %v", entries)
			}
			got, readErr := os.ReadFile(filepath.Join(dir, "notes.txt"))
			if readErr != nil || string(got) != "mine\n" {
				t.Fatalf("the refusal changed or removed the caller's file: %q, err=%v", got, readErr)
			}
		})
	}
}
