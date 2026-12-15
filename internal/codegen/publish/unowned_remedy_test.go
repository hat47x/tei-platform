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
// directory that does not exist yet, or one that already holds a generation's
// manifest. Naming only the missing file leaves the caller guessing which of
// the two situations it is in.
func TestTheUnownedRefusalNamesItsRemedy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		create func(t *testing.T, dir string)
	}{
		{"a directory the caller created beforehand", func(t *testing.T, dir string) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"a directory holding a file of the caller's own", func(t *testing.T, dir string) {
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
				publish.ManifestName,
			} {
				if !strings.Contains(message, want) {
					t.Fatalf("the refusal does not name the remedy %q: %s", want, message)
				}
			}
			// The refusal still leaves the directory alone.
			if got, readErr := os.ReadFile(filepath.Join(dir, "notes.txt")); readErr == nil && string(got) != "mine\n" {
				t.Fatalf("the refusal changed the caller's file: %q", got)
			}
			if _, statErr := os.Stat(filepath.Join(dir, "main.go")); !os.IsNotExist(statErr) {
				t.Fatal("the refusal wrote a generated file")
			}
		})
	}
}
