package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// skills/README.md states that it lists every skill, and that a new skill is
// added to the table. Skill directories are added by whoever needs one, which
// is the same way plan/ and tools/ lost index entries before those indexes were
// checked (#2333, #3683).
//
// The check only requires that each directory name appears. It does not judge
// the skill, and it does not read the state the table states: the skill's own
// SKILL.md stays the source for what it does.
func TestSkillsReadmeMentionsEverySkill(t *testing.T) {
	problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("skills/README.md が載せていないSkillがある:\n%s", strings.Join(problems, "\n"))
	}
}

// skillEntryDocumentsMissing returns one message per directory directly under
// skills/ that has no SKILL.md.
//
// The front matter of SKILL.md is what states when a skill applies. A skill
// directory without one cannot be selected by its description, and the index
// links to a page that does not exist.
//
// `tests` is not a skill. skills/README.md says regression tests live in
// skills/tests/, and that directory holds Python tests for the reference
// checker, not a skill with a description. Requiring a SKILL.md there would
// force a fake document into a test-only directory.
func skillEntryDocumentsMissing(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if entry.Name() == "tests" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, entry.Name(), "SKILL.md")); err != nil {
			missing = append(missing, entry.Name()+"/SKILL.md")
		}
	}
	return missing, nil
}

func TestEverySkillHasASkillDocument(t *testing.T) {
	missing, err := skillEntryDocumentsMissing(filepath.Join("..", "..", "skills"))
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) > 0 {
		t.Errorf("SKILL.md を持たないSkillがある:\n%s", strings.Join(missing, "\n"))
	}
}

// The check has to fail when a skill has no SKILL.md, otherwise it cannot keep
// the statement above true.
func TestSkillDocumentCheckDetectsAMissingDocument(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "with-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "with-skill", "SKILL.md"), []byte("---\nname: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "without-skill"), 0o755); err != nil {
		t.Fatal(err)
	}
	missing, err := skillEntryDocumentsMissing(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "without-skill/SKILL.md" {
		t.Fatalf("a skill without SKILL.md was not reported: %v", missing)
	}
}
