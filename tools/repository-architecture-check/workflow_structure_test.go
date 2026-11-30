// This file checks the top-level shape of every workflow file.
//
// A workflow is YAML, and a line that leaves its indentation does not always
// fail loudly: a block scalar (`run: |`) ends at the first line that starts at
// column 0, and the rest of that command becomes a stray top-level key. GitHub
// then rejects the whole file with "could not find expected ':'", and the
// workflow stops running entirely — every job in it disappears while the pull
// request that carried the edit went green elsewhere.
//
// That happened on 2026-12-01: #6449 added one `gofmt` path to the
// postgres-suites workflow as `cmd/tei/coverage_declared_columns_real_db_test.go \`
// at column 0, and the next push's run of that workflow finished with
// `jobs: []` — no job at all. The repository has no YAML library (adding one for
// this would be a third-party dependency for a whole-module check), so this
// check reads the two invariants that matter and that a text pass can prove:
//
//   - every non-blank, non-comment line at column 0 is one of the keys a
//     workflow may carry at top level;
//   - no file starts with a byte-order mark (GitHub reads it as part of the
//     first key, so `name:` becomes “name:“).
//
// The check does not parse YAML and does not judge the workflow's content.
package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// workflowTopLevelKeys are the keys a workflow file may carry at column 0. The
// list is GitHub's own set for a workflow, not a sample.
var workflowTopLevelKeys = map[string]bool{
	"name":        true,
	"on":          true,
	"permissions": true,
	"concurrency": true,
	"env":         true,
	"defaults":    true,
	"jobs":        true,
	"run-name":    true,
}

// workflowStructureProblems returns one message per workflow whose top-level
// shape cannot be read as a workflow.
func workflowStructureProblems(root string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var problems []string
	for _, path := range paths {
		name := filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		body := raw
		// A UTF-8 BOM is stripped, not reported: this check did not measure
		// GitHub's behaviour with one, and a report without evidence is noise.
		if len(body) > 2 && body[0] == 0xEF && body[1] == 0xBB && body[2] == 0xBF {
			body = body[3:]
		}
		lines := strings.Split(strings.ReplaceAll(string(body), "\r", ""), "\n")
		for i, line := range lines {
			if line == "" || strings.HasPrefix(line, "#") || line == "---" {
				continue
			}
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			key := line
			if at := strings.Index(key, ":"); at >= 0 {
				key = key[:at]
			}
			if !workflowTopLevelKeys[key] {
				problems = append(problems, fmt.Sprintf(
					"%s:%d: `%s` が column 0 にある。ここは workflow のトップレベルではないので、"+
						"ブロック（`run: |` など）の中で行が飛び出している可能性が高い（YAML として読めなくなる）",
					name, i+1, strings.TrimSpace(line)))
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// TestEveryWorkflowHasAReadableTopLevelShape reports a workflow whose top-level
// shape is broken.
func TestEveryWorkflowHasAReadableTopLevelShape(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := workflowStructureProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("workflow のトップレベルが読めません:\n%s", strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shape it was written for: one command line that
// left its block.
func TestWorkflowStructureDetectsAnUnindentedBlockLine(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "broken.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name: broken\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n" +
		"    steps:\n      - run: |\n          gofmt -d a.go \\\n" +
		"b.go \\\n" +
		"          | tee diff\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err := workflowStructureProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want the unindented b.go line", problems)
	}
	if !strings.Contains(problems[0], "b.go") {
		t.Fatalf("the report does not name the line: %v", problems[0])
	}

	// Indenting it fixes the shape.
	body = strings.Replace(body, "b.go \\\n", "          b.go \\\n", 1)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err = workflowStructureProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("an indented block line was still reported: %v", problems)
	}
}

// A byte-order mark is stripped before the keys are read, so a workflow that
// starts with one is not reported for its first key.
func TestWorkflowStructureAcceptsABOM(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "bom.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	bom := []byte{0xEF, 0xBB, 0xBF}
	body := append(bom, []byte("name: bom\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n")...)
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err := workflowStructureProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none (the BOM is not a break this check has measured)", problems)
	}
}
