package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The indexes and entry documents whose relative links are checked in both
// directions. TestPlanReadmesMentionEveryEntry keeps an index from forgetting a
// document; this keeps it from naming one that is gone.
var readmeLinkCheckedDirs = []string{
	"../../plan/design",
	"../../plan/evidence",
	"../../plan/research",
	"../../plan/workstreams",
	"../../plan/adr",
	"../../plan/gate",
	"../../plan/evaluations",
	"../../plan/fixtures",
	"../../plan/issues",
	"../../tools",
	"../../docs",
	"../../product",
	"../../requirements",
	"../..",
}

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
// The expectation is "every link resolves", so a new dead link fails here
// rather than surviving as prose.
func TestReadmeLinksResolveToSomethingThatExists(t *testing.T) {
	for _, dir := range readmeLinkCheckedDirs {
		problems, err := CheckReadmeLinksResolve(dir)
		if err != nil {
			// A directory without a README has no index to check. The entry
			// documents are named explicitly, so a missing one is a real gap.
			if os.IsNotExist(err) {
				t.Errorf("%s has no README.md to check: %v", dir, err)
				continue
			}
			t.Fatal(err)
		}
		if len(problems) > 0 {
			t.Errorf("%s/README.md にリンク先が存在しない行がある:\n%s", dir, strings.Join(problems, "\n"))
		}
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
