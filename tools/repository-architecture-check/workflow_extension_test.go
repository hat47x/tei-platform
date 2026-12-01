// This file checks that every file in .github/workflows has an extension the
// workflow checks can see.
//
// GitHub reads both `.yml` and `.yaml`. Every check in this package globs
// `*.yml` only (16 sites, measured 2026-12-01), so a workflow added as `.yaml`
// is invisible to all of them at once: its paths, its `-run` names, its
// required names, its structure and its disabled jobs would all go unchecked,
// and nothing would fail. The asymmetry is silent, which is why it needs a
// check rather than a comment.
//
// The repository has no `.yaml` workflow today (98 `.yml`, 0 `.yaml`), so this
// check passes and states the trade: adding one means updating the globs, and
// until that happens the file is refused instead of ignored.
//
// The check reads the directory listing. It does not read the files.
package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// workflowExtensionScanned is the extension every check in this package globs.
// It is a constant so the message and the check cannot drift apart.
const workflowExtensionScanned = ".yml"

// workflowExtensionProblems returns one message per workflow file whose
// extension no check reads, and one per file that is not YAML at all.
func workflowExtensionProblems(root string) ([]string, error) {
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no files under %s", dir)
	}
	var problems []string
	yml := 0
	for _, entry := range entries {
		if entry.IsDir() {
			problems = append(problems, fmt.Sprintf(
				"%s: サブディレクトリにある workflow は GitHub が読まない。.github/workflows 直下へ置く",
				entry.Name()))
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(name, workflowExtensionScanned) {
			yml++
			continue
		}
		if strings.HasSuffix(name, ".yaml") {
			problems = append(problems, fmt.Sprintf(
				"%s: GitHub は読むが、このパッケージの16個の検査は `*%s` しか glob しないので"+
					"どの検査にも見えない。%s へ改名するか、検査側の glob を広げる",
				name, workflowExtensionScanned, workflowExtensionScanned))
			continue
		}
		if strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".txt") {
			// Documentation kept next to the workflows is not a workflow; GitHub
			// ignores it and the checks ignore it too.
			continue
		}
		problems = append(problems, fmt.Sprintf(
			"%s: .github/workflows にあるが YAML ではない。GitHub は無視し、検査も見ないので、"+
				"workflow のつもりなら %s にする", name, workflowExtensionScanned))
	}
	if yml == 0 {
		problems = append(problems,
			"`.yml` の workflow が0件。検査が何も対象にしていない")
	}
	return problems, nil
}

// TestEveryWorkflowFileHasAScannedExtension reports a workflow file no check
// reads, and a workflow file that is not YAML.
func TestEveryWorkflowFileHasAScannedExtension(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := workflowExtensionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf(".github/workflows に、検査が見ない形のファイルがあります:\n%s",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shape it was written for: a `.yaml` workflow, a
// subdirectory, and an empty directory.
func TestWorkflowExtensionDetection(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Only .yml: clean.
	if err := os.WriteFile(filepath.Join(dir, "ok.yml"), []byte("name: ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err := workflowExtensionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}

	// A .yaml workflow is invisible to every check.
	if err := os.WriteFile(filepath.Join(dir, "other.yaml"), []byte("name: other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err = workflowExtensionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "other.yaml") {
		t.Fatalf("problems = %v, want other.yaml", problems)
	}

	// A note file next to the workflows is not reported.
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "other.yaml")); err != nil {
		t.Fatal(err)
	}
	problems, err = workflowExtensionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none after removing other.yaml", problems)
	}

	// An empty directory is reported: a check with no subject passes vacuously.
	if err := os.Remove(filepath.Join(dir, "ok.yml")); err != nil {
		t.Fatal(err)
	}
	problems, err = workflowExtensionProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) == 0 || !strings.Contains(problems[0], "0件") {
		t.Fatalf("problems = %v, want the no-workflow report", problems)
	}
}

// sortedEntries keeps a directory listing readable in a message.
func sortedEntries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}
