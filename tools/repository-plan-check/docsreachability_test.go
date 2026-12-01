package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docs/README.md says it is an excerpt rather than a complete listing, so the
// listing cannot be the check. Reachability can: a page a reader can follow a
// link to is findable, and a page nothing links to is not.
func TestEveryDocsPageIsReachable(t *testing.T) {
	problems, err := docsPageProblems(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("%s", docsPageProblemMessage(problems))
	}
}

// The negative control: a page nothing links to must be reported, or the test
// above could pass by never looking.
func TestDocsReachabilityReportsAnOrphanPage(t *testing.T) {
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
	write("README.md", "# repo\n\n- [docs](docs/README.md)\n")
	write("AGENTS.md", "# agents\n")
	write("CONTRIBUTING.md", "# contributing\n")
	write("docs/README.md", "# docs\n\n- [linked](linked.md)\n")
	write("docs/linked.md", "# linked\n\n- [deep](deep.md)\n")
	write("docs/deep.md", "# deep\n")
	write("docs/orphan.md", "# orphan\n")

	problems, err := docsPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "docs/orphan.md") {
		t.Fatalf("problems = %v, want exactly docs/orphan.md", problems)
	}
}

// A page reached only through another page counts: the check follows links, it
// does not require a row in docs/README.md.
func TestDocsReachabilityFollowsLinksTransitively(t *testing.T) {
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
	write("README.md", "# repo\n\n- [docs](docs/README.md)\n")
	write("AGENTS.md", "# agents\n")
	write("CONTRIBUTING.md", "# contributing\n")
	write("docs/README.md", "# docs\n\n- [a](a.md)\n")
	write("docs/a.md", "# a\n\n- [b](b.md)\n")
	write("docs/b.md", "# b\n")

	problems, err := docsPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a transitively linked page was reported unreachable: %v", problems)
	}
}

// A link inside a fenced code block is a quotation, not a link, so it must not
// make a page look reachable.
func TestDocsReachabilityIgnoresLinksInsideCodeFences(t *testing.T) {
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
	write("README.md", "# repo\n\n- [docs](docs/README.md)\n")
	write("AGENTS.md", "# agents\n")
	write("CONTRIBUTING.md", "# contributing\n")
	write("docs/README.md", "# docs\n\n```markdown\n- [quoted](quoted.md)\n```\n")
	write("docs/quoted.md", "# quoted\n")

	problems, err := docsPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "docs/quoted.md") {
		t.Fatalf("problems = %v, want docs/quoted.md reported", problems)
	}
}
