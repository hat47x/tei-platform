package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An anchor link that names a section number the target does not have still
// passes the file-level link check, but the reader lands at the top of the page.
func TestInternalAnchorsLandOnAnExistingSection(t *testing.T) {
	problems, err := anchorProblems(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("内部アンカーの節番号が無いリンクが %d 件あります:\n  %s",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// The negative control: a fragment naming a section the target does not have
// must be reported, or the check above could pass by never looking.
func TestAnchorCheckReportsAMissingSectionNumber(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("plan/a.md", "# a\n\n- [ok](b.md#10-結論)\n- [bad](b.md#99-無い節)\n")
	write("plan/b.md", "# b\n\n## 10. 結論\n")

	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "99-無い節") {
		t.Fatalf("problems = %v, want exactly the missing section", problems)
	}
}

// A sub-section number is compared with its dots removed, so `#111-` matches
// §11.1.
func TestAnchorCheckAcceptsASubsectionNumber(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/a.md", "# a\n\n- [sub](quality.md#111-非公開資料)\n")
	write("docs/quality.md", "# quality\n\n### 11.1 非公開資料を指すときの書き方\n")

	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a valid subsection anchor was reported missing: %v", problems)
	}
}

// An anchor on an external URL, and a same-document anchor, are not judged.
// An external URL's fragment names another site's anchor, so it is not judged.
func TestAnchorCheckIgnoresExternalFragments(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n- [external](https://example.com/x.md#99-節)\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("an external fragment was judged: %v", problems)
	}
}

// A same-document fragment that names a section the document has is accepted.
func TestAnchorCheckAcceptsASameDocumentFragment(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n- [local](#11-節)\n\n## 11. 節\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a same-document fragment that resolves was reported: %v", problems)
	}
}

// A same-document fragment whose section the document does not have is reported.
// This is the negative control for the same-document branch: without it the
// branch could accept everything and still pass the tests above.
func TestAnchorCheckReportsAMissingSameDocumentSection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n- [local](#447-節)\n\n## 11. 節\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "#447-") {
		t.Fatalf("a same-document fragment to a missing section was not reported: %v", problems)
	}
}

// A heading that starts with a date produces a numeric-looking slug prefix
// (`2026-11-09-...`). A four-digit prefix is a year, not a section number, so the
// link is not judged and a correct link stays correct.
func TestAnchorCheckIgnoresDatePrefixedFragments(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# a\n\n- [dated](#2026-11-09-横断統合)\n\n## 11. 節\n"
	if err := os.WriteFile(filepath.Join(root, "plan", "a.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a date-prefixed fragment was judged as a section number: %v", problems)
	}
}

// A numbered heading inside a fenced code block is quoted text, not a section.
func TestAnchorCheckIgnoresHeadingsInsideCodeFences(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("plan/a.md", "# a\n\n- [quoted](b.md#99-引用された節)\n")
	write("plan/b.md", "# b\n\n```markdown\n## 99. 引用された節\n```\n\n## 1. 実在する節\n")

	problems, err := anchorProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want the quoted section reported missing", problems)
	}
}
