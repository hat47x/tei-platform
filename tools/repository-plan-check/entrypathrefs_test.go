package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEntryDocumentsNameExistingPaths pins the rule that an entry document only
// names paths a reader can actually open.
//
// The text is how the entry documents point at `docs/status.md`, `plan/` and
// `cmd/tei`, and nothing checked it: docs/README.md carried a `docs/audits/`
// row for a directory that does not exist for weeks, and the same shape can
// appear in any code span. #6231 removed that row by hand; this keeps the next
// one from surviving.
func TestEntryDocumentsNameExistingPaths(t *testing.T) {
	problems, err := entryPathRefProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("入口文書が実在しないパスを名指しています:\n%s\n"+
			"存在するパスへ直すか、リポジトリのパスではないなら entryPathReferenceAllowed に理由を書いて追加してください。",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail when a path is gone, otherwise it cannot keep the rule
// true. This builds a small repository-shaped tree rather than editing the
// real entry documents.
func TestEntryPathRefCheckDetectsAMissingPath(t *testing.T) {
	root := t.TempDir()
	dirs := []string{"docs", "plan", "tools", "cmd", ".github"}
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writes := map[string]string{
		"docs/README.md":    "# docs\n\n`docs/kept.md` と `docs/gone/` を読む。\n",
		"docs/kept.md":      "# kept\n",
		"tools/README.md":   "# tools\n\n`some-tool/` は tools/ の下にある。\n",
		"plan/README.md":    "# plan\n\n`../docs/kept.md` を読む。\n",
		"tools/some-tool":   "",
		"AGENTS.md":         "# agents\n",
		"CLAUDE.md":         "# claude\n",
		"CONTRIBUTING.md":   "# contributing\n",
		"README.md":         "# root\n",
		"product/README.md": "# product\n",
	}
	for rel, body := range writes {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The check reads a fixed list of entry documents; give the ones this
	// fixture does not write a home so the only problem is the intended one.
	for _, rel := range entryDocuments {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# empty\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	problems, err := entryPathRefProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want exactly docs/gone/", problems)
	}
	if !strings.Contains(problems[0], "docs/gone/") {
		t.Fatalf("problems = %v, want the missing directory", problems)
	}

	// Creating the directory satisfies the reference.
	if err := os.MkdirAll(filepath.Join(root, "docs", "gone"), 0o755); err != nil {
		t.Fatal(err)
	}
	problems, err = entryPathRefProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a created directory was still reported missing: %v", problems)
	}
}

// A bare name and a flag are not repository paths, and must not be reported as
// missing ones.
func TestBareNamesAndFlagsAreNotPaths(t *testing.T) {
	topLevel := map[string]bool{"docs": true, "cmd": true}
	for _, span := range []string{"go.mod", "-workspace", "value", "tei.exe", "v4"} {
		if looksLikeRepositoryPath(span, topLevel) {
			t.Errorf("%q was treated as a repository path", span)
		}
	}
	for _, span := range []string{"docs/", "docs/status.md", "cmd/tei"} {
		if !looksLikeRepositoryPath(span, topLevel) {
			t.Errorf("%q was not treated as a repository path", span)
		}
	}
}

// The allowlist exists for a named fact, and an entry that no longer matches a
// code span is stale. This keeps the list from quietly growing.
func TestEntryPathReferenceAllowlistIsSmallAndJustified(t *testing.T) {
	const maxAllowed = 3
	if len(entryPathReferenceAllowed) > maxAllowed {
		t.Fatalf("entryPathReferenceAllowed has %d entries (max %d); each entry needs a reason and the list must stay small",
			len(entryPathReferenceAllowed), maxAllowed)
	}
	for span, reason := range entryPathReferenceAllowed {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("allowlist entry %q has no reason", span)
		}
	}
}
