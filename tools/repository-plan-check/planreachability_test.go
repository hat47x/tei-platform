package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// plan/NOW.md and plan/README.md are where a reader starts. A plan page that
// neither reaches, directly or through other pages, is a page nobody will find.
func TestEveryPlanPageIsReachable(t *testing.T) {
	problems, err := planPageProblems(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("plan/ の入口から辿れないページが %d 件あります:\n  %s",
			len(problems), strings.Join(problems, "\n  "))
	}
}

// The negative control: a page nothing links to must be reported.
func TestPlanReachabilityReportsAnOrphanPage(t *testing.T) {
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
	write("plan/README.md", "# plan\n\n- [now](NOW.md)\n- [linked](design/linked.md)\n")
	write("plan/NOW.md", "# now\n")
	write("plan/design/linked.md", "# linked\n")
	write("plan/design/orphan.md", "# orphan\n")

	problems, err := planPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "plan/design/orphan.md") {
		t.Fatalf("problems = %v, want exactly plan/design/orphan.md", problems)
	}
}

// An index that links a directory sends the reader to that directory's README,
// so the README counts as reached. Without this rule a correct index would leave
// its own README looking orphaned.
func TestPlanReachabilityCountsADirectoryLinkAsItsReadme(t *testing.T) {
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
	write("plan/README.md", "# plan\n\n- [now](NOW.md)\n- [fixtures](fixtures/)\n")
	write("plan/NOW.md", "# now\n")
	write("plan/fixtures/README.md", "# fixtures\n")

	problems, err := planPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a directory link did not reach its README: %v", problems)
	}
}

// A page reached only through another page counts.
func TestPlanReachabilityFollowsLinksTransitively(t *testing.T) {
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
	write("plan/README.md", "# plan\n\n- [now](NOW.md)\n- [floor](workstreams/floor.md)\n")
	write("plan/NOW.md", "# now\n")
	write("plan/workstreams/floor.md", "# floor\n\n- [next](next.md)\n")
	write("plan/workstreams/next.md", "# next\n")

	problems, err := planPageProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a transitively linked page was reported unreachable: %v", problems)
	}
}
