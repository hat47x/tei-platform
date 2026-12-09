package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeWorkspace creates a temporary repository root with the given workflows.
func writeWorkspace(t *testing.T, workflows map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(workflowDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range workflows {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The committed README must equal what the workflow files produce. This is the
// check that stops drift: a new workflow, a renamed `name:`, or an added trigger
// all change Render's output, so none of them can pass without regenerating.
func TestWorkflowReadmeMatchesTheWorkflowFiles(t *testing.T) {
	root := filepath.Join("..", "..")
	rendered, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workflowDir), readmeName))
	if err != nil {
		t.Fatal(err)
	}
	if !matches(committed, rendered) {
		t.Errorf(".github/workflows/README.md がワークフローの実体と一致しません。"+
			"`go run ./tools/repository-workflow-inventory -write` で作り直してください"+
			"（生成物 %d 行 / コミット済み %d 行）",
			len(strings.Split(rendered, "\n")), len(strings.Split(string(committed), "\n")))
	}
}

// A new workflow changes the rendered text, so a README that was correct before
// is wrong after.
func TestRenderChangesWhenAWorkflowIsAdded(t *testing.T) {
	root := writeWorkspace(t, map[string]string{"a.yml": "name: A\non:\n  pull_request:\n"})
	before, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(workflowDir), "b.yml"),
		[]byte("name: B\non:\n  push:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("adding a workflow did not change the rendered index")
	}
	if !strings.Contains(after, "b.yml") {
		t.Fatalf("the new workflow is not listed:\n%s", after)
	}
}

// Changing a workflow's `name:` changes the rendered text even though the file
// list is the same. This is the drift the "is the file named" check cannot see,
// which is why the whole index is compared.
func TestRenderChangesWhenANameChanges(t *testing.T) {
	root := writeWorkspace(t, map[string]string{"a.yml": "name: Before\non:\n  push:\n"})
	before, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(workflowDir), "a.yml"),
		[]byte("name: After\non:\n  push:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("renaming a workflow did not change the rendered index")
	}
	if !strings.Contains(after, "After") {
		t.Fatalf("the new name is not in the index:\n%s", after)
	}
}

// A trigger added to an existing workflow changes the rendered text.
func TestRenderChangesWhenATriggerIsAdded(t *testing.T) {
	root := writeWorkspace(t, map[string]string{"a.yml": "name: A\non:\n  pull_request:\n"})
	before, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(workflowDir), "a.yml"),
		[]byte("name: A\non:\n  pull_request:\n  schedule:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("adding a trigger did not change the rendered index")
	}
	if !strings.Contains(after, "`schedule`") {
		t.Fatalf("the added trigger is not in the index:\n%s", after)
	}
}

// A stale README must not compare equal, and a CRLF copy of the same text must.
func TestMatchesDetectsDriftAndToleratesLineEndings(t *testing.T) {
	rendered := "# index\n\nline\n"
	if matches([]byte("# stale\n"), rendered) {
		t.Fatal("a stale README compared equal to the rendered index")
	}
	if !matches([]byte(strings.ReplaceAll(rendered, "\n", "\r\n")), rendered) {
		t.Fatal("a CRLF copy of the same text was reported as drift")
	}
}

// A workflow whose `on:` uses the one-line list form is still read.
func TestEventsOfReadsTheOneLineForm(t *testing.T) {
	got := eventsOf("name: A\non: [push, pull_request]\n")
	if len(got) != 2 || got[0] != "push" || got[1] != "pull_request" {
		t.Fatalf("eventsOf = %v, want [push pull_request]", got)
	}
}

// A workflow with no `name:` field is reported, not left blank.
func TestFieldValueReportsAMissingName(t *testing.T) {
	if got := fieldValue("on: [push]\n", "name"); got != "(no name field)" {
		t.Fatalf("fieldValue = %q, want the placeholder", got)
	}
}

// The table sorts by file name, so the index does not depend on directory order.
func TestRenderSortsByFileName(t *testing.T) {
	root := writeWorkspace(t, map[string]string{
		"z.yml": "name: Z\non:\n  push:\n",
		"a.yml": "name: A\non:\n  push:\n",
	})
	rendered, err := Render(root)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(rendered, "a.yml") > strings.Index(rendered, "z.yml") {
		t.Fatalf("rows are not sorted by file name:\n%s", rendered)
	}
}
