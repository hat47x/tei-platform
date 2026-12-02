package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// examples/README.md states that it lists every runnable example, and that its
// table is the path a first-time reader follows. An index that says "every"
// drifts unless something checks it: plan/ and tools/ both lost entries this
// way before their indexes were checked (#2333, #3683). Examples are what a new
// developer is most likely to add, so the index is checked from the start
// rather than after it has drifted.
//
// The check only requires that each directory name appears. It does not judge
// how the example is described, and it does not read the example's own stated
// state: the example's README stays the source for that.
func TestExamplesReadmeMentionsEveryExample(t *testing.T) {
	problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", "examples"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("examples/README.md が載せていない例がある:\n%s", strings.Join(problems, "\n"))
	}
}

// exampleReadmesMissing returns one message per directory directly under
// examples/ that has no README.md.
//
// An example without a README has nowhere to say what it does not prove, and the
// index has nothing to link to. Measured on 2026-12-02: first-capability-effect,
// process-plugin and runtime-reattach had no README, so the only description of
// them was a passing mention inside another document. That mention is a
// sentence about the tool, not a statement of the example's limits.
func exampleReadmesMissing(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, entry.Name(), "README.md")); err != nil {
			missing = append(missing, entry.Name()+"/README.md")
		}
	}
	return missing, nil
}

func TestEveryExampleHasAReadme(t *testing.T) {
	missing, err := exampleReadmesMissing(filepath.Join("..", "..", "examples"))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("README.md を持たない例がある:\n%s", strings.Join(missing, "\n"))
	}
}

// The check has to fail when an example has no README, otherwise it cannot keep
// the statement above true.
func TestExampleReadmeCheckDetectsAMissingReadme(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "with-readme"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "with-readme", "README.md"), []byte("# 例\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "without-readme"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing, err := exampleReadmesMissing(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "without-readme/README.md" {
		t.Fatalf("an example without a README was not reported: %v", missing)
	}
}
