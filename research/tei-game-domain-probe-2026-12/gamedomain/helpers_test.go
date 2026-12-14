package gamedomain_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyTree copies a Workspace directory into a temporary root so a test can
// mutate one file without touching the probe's own Workspace.
func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, relative)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatalf("copy %s: %v", from, err)
	}
}

// rewrite replaces one occurrence of old with replacement, and fails when the
// text is not there: a mutation that changed nothing would look like evidence.
func rewrite(t *testing.T, path, old, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	body := string(raw)
	if strings.Count(body, old) != 1 {
		t.Fatalf("%s holds %d occurrences of %q; a mutation needs exactly one",
			path, strings.Count(body, old), old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(body, old, replacement, 1)), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
