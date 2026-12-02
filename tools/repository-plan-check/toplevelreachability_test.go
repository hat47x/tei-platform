package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A reader is told to read the README of the directory they work in. A
// top-level README that nothing links to is a directory nobody is sent to.
func TestEveryTopLevelReadmeIsReachable(t *testing.T) {
	problems, err := topLevelReadmeProblems(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("入口から辿れないトップレベルREADMEが %d 件あります:\n  %s",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// The negative control: a top-level README nothing links to must be reported.
func TestTopLevelReachabilityReportsAnOrphanReadme(t *testing.T) {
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
	write("README.md", "# repo\n\n- [core](core/README.md)\n")
	write("AGENTS.md", "# agents\n")
	write("CONTRIBUTING.md", "# contributing\n")
	write("plan/NOW.md", "# now\n")
	write("core/README.md", "# core\n")
	write("product/README.md", "# product\n")

	problems, err := topLevelReadmeProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "product/README.md") {
		t.Fatalf("problems = %v, want exactly product/README.md", problems)
	}
}

// A link to a directory reaches that directory's README.
func TestTopLevelReachabilityCountsADirectoryLinkAsItsReadme(t *testing.T) {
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
	write("README.md", "# repo\n\n- [product](product/)\n")
	write("AGENTS.md", "# agents\n")
	write("CONTRIBUTING.md", "# contributing\n")
	write("plan/NOW.md", "# now\n")
	write("product/README.md", "# product\n")

	problems, err := topLevelReadmeProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a directory link did not reach its README: %v", problems)
	}
}

// A top-level README reached through another page counts.
func TestTopLevelReachabilityFollowsLinksTransitively(t *testing.T) {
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
	write("plan/NOW.md", "# now\n")
	write("docs/README.md", "# docs\n\n- [tools](../tools/README.md)\n")
	write("tools/README.md", "# tools\n")

	problems, err := topLevelReadmeProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a transitively linked README was reported unreachable: %v", problems)
	}
}
