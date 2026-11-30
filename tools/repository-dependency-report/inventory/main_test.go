package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func put(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	runGit(t, root, "init", "-q", "--template=")
	put(t, root, "tools/README.md", "| ["+"\x60"+"alpha/"+"\x60"+"](alpha/) | sample |\n| ["+"\x60"+"missing/"+"\x60"+"](missing/) | stale |\n")
	put(t, root, "tools/alpha/main.go", "package main\n")
	put(t, root, "tools/alpha/testdata/input.txt", "input\n")
	put(t, root, "tools/check.sh", "exit 0\n")
	put(t, root, ".github/workflows/b.yml", "name: test\n# tools/alpha is only a comment\nrun: go run ./tools/alpha\npaths: [tools/check.sh]\nrun2: echo tools/alpha-other\nrun3: echo unrelated/tools/alpha\n")
	commitFixture(t, root, "fixture")
	return root
}

func commitFixture(t *testing.T, root, message string) {
	t.Helper()
	runGit(t, root, "add", ".")
	runGit(t, root, "-c", "user.name=Inventory Test", "-c", "user.email=inventory@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", message)
}

func TestInventoryCommittedSnapshot(t *testing.T) {
	root := fixture(t)
	r, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	wantAssets := []asset{{"tools/README.md", "entry", 1}, {"tools/alpha", "directory", 2}, {"tools/check.sh", "entry", 1}}
	if !reflect.DeepEqual(r.Assets, wantAssets) || r.WorkflowFiles != 1 {
		t.Fatalf("unexpected asset inventory: %+v", r)
	}
	wantRefs := []reference{
		{"tools/README.md", 1, "tools/alpha", "readme-table-link", "top-level-found"},
		{"tools/README.md", 2, "tools/missing", "readme-table-link", "top-level-not-found"},
		{".github/workflows/b.yml", 2, "tools/alpha", "workflow-literal-candidate", "top-level-found"},
		{".github/workflows/b.yml", 3, "tools/alpha", "workflow-literal-candidate", "top-level-found"},
		{".github/workflows/b.yml", 4, "tools/check.sh", "workflow-literal-candidate", "top-level-found"},
		{".github/workflows/b.yml", 5, "tools/alpha-other", "workflow-literal-candidate", "top-level-not-found"},
	}
	if !reflect.DeepEqual(r.References, wantRefs) {
		t.Fatalf("references: got %+v, want %+v", r.References, wantRefs)
	}
	// Neither staged, unstaged nor untracked changes belong to HEAD.
	put(t, root, "tools/extra.go", "package main\n")
	runGit(t, root, "add", "tools/extra.go")
	put(t, root, "tools/README.md", "changed\n")
	put(t, root, "tools/untracked.txt", "untracked\n")
	r2, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(r2)
	if string(a) != string(b) {
		t.Fatalf("committed snapshot changed: %s != %s", a, b)
	}
}

func TestInventoryMissingReadmeFails(t *testing.T) {
	root := fixture(t)
	runGit(t, root, "rm", "tools/README.md")
	runGit(t, root, "-c", "user.name=Inventory Test", "-c", "user.email=inventory@example.invalid", "-c", "commit.gpgsign=false", "commit", "-qm", "remove readme")
	if _, err := collect(root); err == nil {
		t.Fatal("missing README must not appear as an empty successful scan")
	}
	if _, err := collect(filepath.Join(root, "tools")); err == nil {
		t.Fatal("subdirectory is not the repository root")
	}
}

func TestInventoryIgnoresGitReplacements(t *testing.T) {
	root := fixture(t)
	put(t, root, "tools/new.txt", "new\n")
	put(t, root, "tools/README.md", "| [\x60new.txt\x60](new.txt) | new |\n")
	put(t, root, ".github/workflows/b.yml", "run: echo tools/new.txt\n")
	commitFixture(t, root, "new snapshot")
	want, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, object, replacement string
	}{
		{"readme blob", "HEAD:tools/README.md", "HEAD^:tools/README.md"},
		{"workflow blob", "HEAD:.github/workflows/b.yml", "HEAD^:.github/workflows/b.yml"},
		{"tree", "HEAD^{tree}", "HEAD^^{tree}"},
		{"commit", "HEAD", "HEAD^"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runGit(t, root, "replace", tc.object, tc.replacement)
			t.Cleanup(func() { runGit(t, root, "--no-replace-objects", "replace", "-d", tc.object) })
			got, err := collect(root)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("replacement changed inventory: got %+v, want %+v", got, want)
			}
		})
	}
}

func TestInventoryDirectWorkflowYAML(t *testing.T) {
	root := fixture(t)
	put(t, root, ".github/workflows/a.yaml", "run: echo tools/alpha/main.go\n")
	put(t, root, ".github/workflows/nested/skip.yml", "run: echo tools/nested\n")
	put(t, root, ".github/workflows/nested/skip.yaml", "run: echo tools/nested\n")
	put(t, root, ".github/workflows/skip.txt", "run: echo tools/text\n")
	commitFixture(t, root, "workflow paths")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorkflowFiles != 2 {
		t.Fatalf("workflow count: got %d, want 2", got.WorkflowFiles)
	}
	want := reference{".github/workflows/a.yaml", 1, "tools/alpha", "workflow-literal-candidate", "top-level-found"}
	if len(got.References) != 7 || got.References[2] != want {
		t.Fatalf("expected seven references with %+v after the README entries, got %+v", want, got.References)
	}
}

func TestInventoryWorkflowPlusSegments(t *testing.T) {
	root := fixture(t)
	put(t, root, "tools/c++/main.go", "package main\n")
	put(t, root, ".github/workflows/b.yml", "run: echo ./tools/c++/main.go tools/alpha+suffix unrelated+tools/alpha\n")
	commitFixture(t, root, "workflow plus paths")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []reference{
		{"tools/README.md", 1, "tools/alpha", "readme-table-link", "top-level-found"},
		{"tools/README.md", 2, "tools/missing", "readme-table-link", "top-level-not-found"},
		{".github/workflows/b.yml", 1, "tools/c++", "workflow-literal-candidate", "top-level-found"},
		{".github/workflows/b.yml", 1, "tools/alpha+suffix", "workflow-literal-candidate", "top-level-not-found"},
	}
	if !reflect.DeepEqual(got.References, want) {
		t.Fatalf("references: got %+v, want %+v", got.References, want)
	}
}

func TestInventoryReadmeRelativeFragments(t *testing.T) {
	root := fixture(t)
	put(t, root, ".github/workflows/b.yml", "name: test\n")
	put(t, root, "tools/README.md", "| [\x60alpha\x60](alpha#usage) |\n"+
		"| [\x60nested\x60](./alpha/main.go#example) |\n"+
		"| [\x60missing\x60](missing#usage) |\n"+
		"| [\x60local anchor\x60](#usage/example) |\n"+
		"| [\x60relative anchor\x60](./#usage) |\n"+
		"| [\x60external\x60](https://example.invalid/tools/alpha#usage) |\n"+
		"| [\x60parent\x60](../tools/alpha#usage) |\n")
	commitFixture(t, root, "readme fragments")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []reference{
		{"tools/README.md", 1, "tools/alpha", "readme-table-link", "top-level-found"},
		{"tools/README.md", 2, "tools/alpha", "readme-table-link", "top-level-found"},
		{"tools/README.md", 3, "tools/missing", "readme-table-link", "top-level-not-found"},
	}
	if !reflect.DeepEqual(got.References, want) {
		t.Fatalf("references: got %+v, want %+v", got.References, want)
	}
}
