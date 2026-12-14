// This file keeps repository links in the documentation pointing at the
// repository.
//
// The repository is github.com/hat47x/tei-platform. A link written as
// `https://github.com/tei-platform/...` drops the owner and 404s: the issue or
// pull request number a document cites as its evidence cannot be opened. On
// 2026-12-13 six files carried 22 such links (docs/status.md alone had eight,
// plan/NOW.md five), and no check read the URLs of cited evidence.
//
// The rule is exact rather than heuristic: the fragment
// `github.com/tei-platform/` is never a correct repository URL here, so a
// finding is always a defect. A sibling repository whose path starts with
// something else is unaffected.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ownerlessRepoURL is the fragment that identifies a link missing the owner.
const ownerlessRepoURL = "github.com/tei-platform/"

// ownerlessRepositoryLinks reports files (relative to root) that contain the
// fragment. The walker is the repository-wide one the other checks share, so
// the same ignore rules apply (git-ignored local state, node_modules, .git).
func ownerlessRepositoryLinks(root string) ([]string, error) {
	var problems []string
	err := walkMarkdown(root, func(rel, text string) {
		if strings.Contains(text, ownerlessRepoURL) {
			problems = append(problems, filepath.ToSlash(rel))
		}
	})
	if err != nil {
		return nil, fmt.Errorf("walk %s: %w", root, err)
	}
	return problems, nil
}

// TestDocumentsUseTheRepositoryOwnerInLinks pins the rule.
func TestDocumentsUseTheRepositoryOwnerInLinks(t *testing.T) {
	problems, err := ownerlessRepositoryLinks(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("リポジトリのリンクに owner がありません（https://%s... は404になります）:\n%s\n"+
			"https://github.com/hat47x/tei-platform/... へ直してください。",
			ownerlessRepoURL, strings.Join(problems, "\n"))
	}
}

// The check has to fail when the fragment is present, otherwise it cannot keep
// the rule true. This uses a synthetic tree rather than editing the documents.
func TestOwnerlessLinkCheckDetectsAFragment(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, body string) {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join("docs", "bad.md"), "see [x](https://github.com/tei-platform/issues/4411)\n")
	write(filepath.Join("docs", "good.md"), "see [x](https://github.com/hat47x/tei-platform/issues/4411)\n")

	problems, err := ownerlessRepositoryLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || problems[0] != "docs/bad.md" {
		t.Fatalf("ownerlessRepositoryLinks=%v, want [docs/bad.md]", problems)
	}
}
