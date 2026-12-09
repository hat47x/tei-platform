package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The indexes that state they list every document in their directory. A new
// document in one of them fails here until the index names it, which is what
// keeps a stated "all" from drifting (#3683).
func TestPlanReadmesMentionEveryEntry(t *testing.T) {
	for _, dir := range []string{"design", "evidence", "research", "workstreams"} {
		problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", "plan", dir))
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) > 0 {
			t.Errorf("plan/%s/README.md が載せていないエントリがある:\n%s", dir, strings.Join(problems, "\n"))
		}
	}
}

// reference/README.md now states that it lists the entry of every subdirectory.
// That claim is what makes the directory navigable: it holds 73 subdirectories,
// and before this index existed the README linked four of them, so a reader had
// to list the directory to find the rest. A subdirectory added later must not
// silently fall outside the index, so the same check that guards plan/ guards
// this claim.
func TestReferenceReadmeMentionsEverySubdirectory(t *testing.T) {
	problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", "reference"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("reference/README.md が載せていないサブディレクトリがある:\n%s", strings.Join(problems, "\n"))
	}
}

// tools/README.md states that its table lists every directory here and every
// executable file directly under tools/. The claim drifted twice (#2333 then
// #3683) because nothing checked it, so it is checked now.
//
// The README was split into an index plus one file per category (244 entries,
// 349 lines) because a reader looking for one tool had to scan the whole file.
// The index no longer repeats the entry names; it links to the category files,
// and the check reads the names from there.
func TestToolsReadmeMentionsEveryEntry(t *testing.T) {
	problems, err := CheckReadmeIndexMentionsEntries(filepath.Join("..", "..", "tools"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("tools/README.md（と索引の節）が載せていないエントリがある:\n%s", strings.Join(problems, "\n"))
	}
}

// A new directory that no category file lists must still fail, even though the
// index itself does not name entries: the names are read from the linked
// section files, so an entry absent from every one of them is absent.
func TestToolsReadmeIndexDetectsAMissingEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "reference-new-tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sections"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 索引\n\n- [分類A](sections/a.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sections", "a.md"), []byte("| [`existing/`](existing/) | x |\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeIndexMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "reference-new-tool") {
		t.Fatalf("a directory absent from the index and its sections was not reported: %v", problems)
	}
}

// An index that links to a section file which does not exist must fail. A dead
// link in an index is the failure a split introduces.
func TestToolsReadmeIndexDetectsADeadSectionLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 索引\n\n- [分類A](sections/missing.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeIndexMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "sections/missing.md") {
		t.Fatalf("a dead section link was not reported: %v", problems)
	}
}

// A name split across a hyphen is not the same name: a section that writes
// `reference-build` must not satisfy `reference-build-artifact`.
func TestToolsReadmeIndexDoesNotAcceptASubstring(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "reference-build-artifact"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "sections"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 索引\n\n- [分類A](sections/a.md)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sections", "a.md"), []byte("`reference-build` のみ\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeIndexMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "reference-build-artifact") {
		t.Fatalf("a substring was accepted as the entry name: %v", problems)
	}
}

// The check has to fail when an entry is dropped, otherwise it cannot keep the
// statement above true.
func TestToolsReadmeCheckDetectsAMissingEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "reference-new-tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 索引\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "reference-new-tool") {
		t.Fatalf("a directory absent from the README was not reported: %v", problems)
	}
}

func TestReadmeMentionCheckReportsMissingEntries(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"A.md", "B.md", ".hidden"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "other"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("[a](A.md) [sub](sub/)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(problems, "\n")
	if got != "B.md: README.md に載っていない\nother: README.md に載っていない" {
		t.Fatalf("problems = %q", got)
	}
}

// .github/workflows/README.md states that it lists every workflow in the
// directory. 109 workflow files had no index at all until it was added, so
// finding the workflow that covers a path meant opening files. The statement is
// checked here for the same reason tools/README.md's is: a claim that is not
// checked drifts.
func TestWorkflowReadmeMentionsEveryWorkflow(t *testing.T) {
	problems, err := CheckReadmeMentionsEntries(filepath.Join("..", "..", ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf(".github/workflows/README.md が載せていないワークフローがある:\n%s", strings.Join(problems, "\n"))
	}
}

// A workflow added without an index entry must be reported.
func TestWorkflowReadmeCheckDetectsAMissingWorkflow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "new-check.yml"), []byte("name: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# 索引\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "new-check.yml") {
		t.Fatalf("a workflow absent from the index was not reported: %v", problems)
	}
}

// The "（N件）" claim on each index line was unchecked and had drifted in five
// sections by 2026-12-10. A reader choosing a category by size was reading a
// number nobody had verified, and removing duplicate rows made three of those
// drift further.
func TestToolsReadmeSectionCountsMatchTheSections(t *testing.T) {
	problems, err := CheckReadmeSectionCounts(filepath.Join("..", "..", "tools"))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("索引の件数が節の実数と合わない:\n%s", strings.Join(problems, "\n"))
	}
}

// A count that does not match must fail, and a row with no count claim at all is
// left to the other checks (it may describe something that is not a list).
func TestToolsReadmeSectionCountDetectsADrift(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "readme-sections"), 0o755); err != nil {
		t.Fatal(err)
	}
	readme := "# 索引\n\n- [分類A](readme-sections/a.md): 説明（3件）\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	// Two rows, claim says three.
	section := "| [`a/`](a/) | x |\n| [`b/`](b/) | y |\n"
	if err := os.WriteFile(filepath.Join(dir, "readme-sections", "a.md"), []byte(section), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeSectionCounts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "3件") || !strings.Contains(problems[0], "2件") {
		t.Fatalf("a drifted count was not reported: %v", problems)
	}
}

// An entry listed twice in one section is an index defect the presence check
// cannot see (the name is there, so it reads as "listed"). main carried
// reference-unit-conversion three times in one section on 2026-12-10.
func TestToolsReadmeIndexDetectsADuplicateEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "readme-sections"), 0o755); err != nil {
		t.Fatal(err)
	}
	readme := "# 索引\n\n- [分類A](readme-sections/a.md): 説明（1件）\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	section := "| [`twice/`](twice/) | first |\n| [`twice/`](twice/) | second |\n"
	if err := os.WriteFile(filepath.Join(dir, "readme-sections", "a.md"), []byte(section), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeIndexMentionsEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, p := range problems {
		if strings.Contains(p, "twice") && strings.Contains(p, "2 回") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a duplicated entry was not reported: %v", problems)
	}
}
