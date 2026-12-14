// This file checks the section-number uniqueness rule declared in
// section_number_uniqueness.go.
package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestTopLevelSectionNumbersAreUnique reports three things:
//
//   - a document that repeats a top-level section number and is not in the
//     allowlist, which means the ambiguity was introduced without a decision,
//   - an allowlist entry whose document no longer repeats a number, which means
//     the renumbering was done and the entry must be removed, and
//   - an allowlist entry that names a document that does not exist.
func TestTopLevelSectionNumbersAreUnique(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	documents, err := measureDuplicateSectionNumbers(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) == 0 {
		t.Fatal("no duplicate section number was found; the measurement is wrong")
	}

	allowed := map[string]bool{}
	for _, rel := range duplicateNumberAllowlist {
		allowed[rel] = true
	}

	var unexpected []string
	for rel, dups := range documents {
		if !allowed[rel] {
			unexpected = append(unexpected, rel+" ("+formatDuplicates(dups)+")")
		}
	}
	sort.Strings(unexpected)
	if len(unexpected) > 0 {
		t.Errorf("%d 件の文書が節番号を重複させています:\n  %s\n"+
			"節番号を一意にするか、理由を添えて許可リストへ入れてください",
			len(unexpected), strings.Join(unexpected, "\n  "))
	}

	for _, rel := range duplicateNumberAllowlist {
		dups, present := documents[rel]
		if !present {
			// Either the document was removed, or it no longer repeats a number.
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
				t.Errorf("許可リストの %s は実在しません。消したなら許可リストから外してください", rel)
			} else if err == nil {
				t.Errorf("許可リストの %s はもう節番号を重複させていません。直したなら許可リストから外してください",
					rel)
			}
			continue
		}
		if len(dups) == 0 {
			t.Errorf("許可リストの %s はもう節番号を重複させていません。直したなら許可リストから外してください", rel)
		}
	}
}

// A document that repeats a number must be reported. Without this control the
// check above could pass by never looking.
func TestSectionNumberUniquenessReportsADuplicate(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n## 13. 最初\n\n## 13. 二つ目\n"
	if err := os.WriteFile(filepath.Join(dir, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	documents, err := measureDuplicateSectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	dups, ok := documents["plan/a.md"]
	if !ok {
		t.Fatalf("the duplicate was not measured: %v", documents)
	}
	if dups["13"] != 2 {
		t.Fatalf("13 counted %d times, want 2", dups["13"])
	}
}

// A heading that starts with a date is not a numbered section, so two dated
// headings are not a duplicate. The digit run in `## 2026-11-09` is followed by a
// hyphen, not a dot.
func TestSectionNumberUniquenessIgnoresDatedHeadings(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n## 2026-11-09 横断統合\n\n## 2026-11-10 追加\n"
	if err := os.WriteFile(filepath.Join(dir, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	documents, err := measureDuplicateSectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 0 {
		t.Fatalf("dated headings were counted as duplicate section numbers: %v", documents)
	}
}

// A subsection number is its own number, so `## 7.1` and `## 7.2` are not
// duplicates of `7`. The top-level `## 7.` is counted once.
func TestSectionNumberUniquenessCountsSubNumbersApart(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n## 7. 実測\n\n## 7.1 表が先に見つけた\n\n## 7.2 逆向き\n"
	if err := os.WriteFile(filepath.Join(dir, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	documents, err := measureDuplicateSectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 0 {
		t.Fatalf("a top-level number with sub-numbered headings was reported as duplicate: %v", documents)
	}
}

// A numbered heading inside a fenced code block is quoted text, not a section.
func TestSectionNumberUniquenessIgnoresCodeFences(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n## 13. 最初\n\n```markdown\n## 13. 引用\n```\n"
	if err := os.WriteFile(filepath.Join(dir, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	documents, err := measureDuplicateSectionNumbers(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) != 0 {
		t.Fatalf("a heading inside a code fence was counted: %v", documents)
	}
}
