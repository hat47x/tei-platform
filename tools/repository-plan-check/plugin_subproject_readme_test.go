package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// plugins/README.md states the rule for a subproject: put one plugin in
// plugins/<name>/ and explain its behaviour, what it provides, its
// dependencies, and how its checks are verified in README.md. One directory
// did not have that README (reference-order-quote-js held only main.mjs), and
// nothing noticed, because no check read the rule. This check makes the rule
// mechanical.

// missingPluginReadmes returns the subdirectory names under plugins/ that have
// no README.md. Only directories are considered: plugins/README.md itself is a
// file and is the rule being enforced, not a subject of it.
func missingPluginReadmes(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		readme := filepath.Join(dir, entry.Name(), "README.md")
		if _, err := os.Stat(readme); err != nil {
			missing = append(missing, entry.Name())
		}
	}
	sort.Strings(missing)
	return missing, nil
}

// TestEveryPluginSubprojectHasAReadme fails when a plugin subdirectory does not
// carry the README the directory rule asks for.
func TestEveryPluginSubprojectHasAReadme(t *testing.T) {
	missing, err := missingPluginReadmes(filepath.Join(repositoryRoot(t), "plugins"))
	if err != nil {
		t.Fatalf("read plugins/: %v", err)
	}
	if len(missing) > 0 {
		t.Fatalf("%d plugin subproject(s) have no README.md: %s", len(missing), strings.Join(missing, ", "))
	}
}

// TestPluginReadmeCheckReportsAMissingReadme pins that the check can fail: one
// directory with a README and one without, and only the latter is reported.
// A check that cannot fail when the rule is broken is not a check.
func TestPluginReadmeCheckReportsAMissingReadme(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"has-readme", "no-readme"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "has-readme", "README.md"), []byte("# plugin"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A file at the top is the index; it must not be mistaken for a subproject.
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# index"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing, err := missingPluginReadmes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "no-readme" {
		t.Fatalf("missing = %v, want [no-readme]", missing)
	}
}
