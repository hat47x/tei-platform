package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadmeLinksResolveToSomethingThatExists keeps a directory README or an
// entry document from naming a target that is not there.
//
// The check that an index mentions every document was prose only in the other
// direction, and the cost was measured: docs/README.md carried a `docs/audits/`
// row for a directory that does not exist. tools/doc-reference-probe reported it
// as an unresolved warning, but that probe states it is not a CI or integration
// condition, so the warning stayed for weeks while the row kept sending readers
// looking for a directory that never existed. #6231 removed the row by hand;
// nothing would have caught the next one.
//
// The check covers every README.md in the repository rather than a named list,
// so a directory added later is covered without editing this test. The
// expectation is "every link resolves", so a new dead link fails here rather
// than surviving as prose.
func TestReadmeLinksResolveToSomethingThatExists(t *testing.T) {
	problems, err := CheckEveryReadmeLinksResolve(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("README.md にリンク先が存在しない行がある:\n%s", strings.Join(problems, "\n"))
	}
}

// TestReadmeLinkCheckDetectsADeadLink is the negative control: without it the
// test above could pass by never looking.
func TestReadmeLinkCheckDetectsADeadLink(t *testing.T) {
	dir := t.TempDir()
	body := "# 索引\n\n" +
		"- [ある](present.md)\n" +
		"- [消えた](vanished.md)\n" +
		"- [節だけ](#索引)\n" +
		"- [外](https://example.com/x.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "present.md"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeLinksResolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "vanished.md") {
		t.Fatalf("a dead link was not reported, or a live one was: %v", problems)
	}
}

// TestReadmeLinkCheckResolvesAgainstTheReadmeDirectory keeps a link that points
// outside the directory working: `../gate/README.md` from plan/evidence is a
// different directory, and resolving it against the wrong base would report a
// dead link that is not dead.
func TestReadmeLinkCheckResolvesAgainstTheReadmeDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "plan", "gate"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plan", "gate", "README.md"), []byte("# gate\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "plan", "evidence")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# 根拠\n\n- [段階判定](../gate/README.md)\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckReadmeLinksResolve(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a link that resolves outside the directory was reported dead: %v", problems)
	}
}

// TestEveryReadmeCheckCoversADirectoryAddedLater is the reason the check walks
// instead of naming directories: a new README with a dead link must fail without
// anyone editing a list.
func TestEveryReadmeCheckCoversADirectoryAddedLater(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "brand", "new")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# 新しい\n\n- [消えた](gone.md)\n"
	if err := os.WriteFile(filepath.Join(nested, "README.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckEveryReadmeLinksResolve(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "gone.md") {
		t.Fatalf("a dead link in a directory nobody listed was not reported: %v", problems)
	}
}

// TestEveryReadmeCheckSkipsInstalledAndGitContent keeps the walk from reading
// node_modules or .git, whose contents are not this repository's documentation.
func TestEveryReadmeCheckSkipsInstalledAndGitContent(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"node_modules/pkg", ".git"} {
		full := filepath.Join(root, filepath.FromSlash(dir))
		if err := os.MkdirAll(full, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "# 入れ物\n\n- [消えた](gone.md)\n"
		if err := os.WriteFile(filepath.Join(full, "README.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := CheckEveryReadmeLinksResolve(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("installed or git content was checked: %v", problems)
	}
}

// TestEveryReadmeCheckSkipsLocalState is the scope this check must keep:
// .local/ holds archived checkouts whose own links point outside this
// repository, so walking it makes the result depend on which archives a machine
// happens to hold. Measured on main after #6283: an archived tei-platform
// checkout's own docs/audits/ links reported 29 dead links that are not this
// repository's to fix, and `go test ./tools/repository-plan-check` failed on
// main. walkMarkdown already holds this scope; the link walk has to agree.
func TestEveryReadmeCheckSkipsLocalState(t *testing.T) {
	root := t.TempDir()
	full := filepath.Join(root, ".local", "archives", "old-checkout", "docs", "audits")
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "# 保管\n\n- [監査](audits/OLD.md)\n"
	if err := os.WriteFile(filepath.Join(full, "README.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := CheckEveryReadmeLinksResolve(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("git-ignored local state was checked: %v", problems)
	}
}
