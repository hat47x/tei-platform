// This file checks that every workflow states a `name:` and that no two state the
// same one.
//
// GitHub reports a workflow run under its `name:`. When a workflow omits `name:`,
// the run is reported under the file path instead, so the status check a branch
// protection rule matches changes from a stable phrase to
// `.github/workflows/<file>.yml`. Two workflows with the same `name:` report
// under one context, so a required check can be satisfied by the wrong workflow.
// Nothing else in this package reads `name:`: the checks here read `on:`, `paths:`,
// `-run`, `required=` and job bodies.
//
// Measured on main at acf69f34b5: 99 workflows, 0 duplicate names, and one file
// whose `name:` starts after a UTF-8 BOM
// (macro-command-boundary-characterization.yml). The BOM is why a plain
// `^name:` search misses it: the first byte of the line is the BOM, not `n`.
// GitHub still reads the name, so this is not a defect there; the check strips
// the BOM before looking, which is what makes the result honest instead of
// reporting a workflow that in fact has a name.
//
// The check reads the workflow text. It does not resolve `${{ }}` expressions: a
// name computed at run time cannot be compared, so the check requires a literal
// name and says so in its message.
package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// workflowNameRe matches the top-level `name:` of a workflow, after BOM removal.
var workflowNameRe = regexp.MustCompile(`^name:\s*(.*)$`)

// workflowNameProblems returns one message per workflow without a literal
// `name:` and one per name two workflows share.
func workflowNameProblems(root string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	named := map[string][]string{}
	var problems []string
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		// A UTF-8 BOM is not part of the text GitHub's YAML parser sees at the
		// key position, but it is the first byte of the line for a line-based
		// reader. Strip it so a BOM does not look like a missing name.
		text := strings.TrimPrefix(string(raw), "\ufeff")
		text = strings.ReplaceAll(text, "\r", "")
		base := filepath.Base(path)
		var name string
		for _, line := range strings.Split(text, "\n") {
			if m := workflowNameRe.FindStringSubmatch(line); m != nil {
				name = strings.TrimSpace(m[1])
				break
			}
			// The name is a top-level key: stop at the first other top-level
			// key so a `name:` inside a step is not mistaken for it.
			if line != "" && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "#") {
				break
			}
		}
		if name == "" {
			problems = append(problems, fmt.Sprintf(
				"%s: トップレベルの `name:` が無い。GitHub は run を**ファイルパス**で報告するので、"+
					"ブランチ保護が照合する check 名が .yml のパスへ変わる。literal な name を書く", base))
			continue
		}
		if strings.Contains(name, "${{") {
			problems = append(problems, fmt.Sprintf(
				"%s: `name:` が式で計算される。この検査は literal な名前しか比べられないので、literal にする", base))
			continue
		}
		named[name] = append(named[name], base)
	}
	var shared []string
	for name, files := range named {
		if len(files) > 1 {
			sort.Strings(files)
			shared = append(shared, fmt.Sprintf(
				"`%s` を %d 個の workflow が共有している: %s。"+
					"GitHub は同名を1つの check context として報告するので、required が別の workflow で満たされうる",
				name, len(files), strings.Join(files, ", ")))
		}
	}
	sort.Strings(shared)
	problems = append(problems, shared...)
	return problems, nil
}

// TestEveryWorkflowHasAUniqueName reports a workflow without a literal name and a
// name that two workflows share.
func TestEveryWorkflowHasAUniqueName(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("workflow の名前が check context を決めます:\n%s", strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shapes it was written for: a missing name, a name
// behind a BOM (which must NOT be reported), a runtime name, and a shared name.
func TestWorkflowNameDetection(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A UTF-8 BOM in front of the name is not a missing name.
	mustWrite(".github/workflows/bom.yml",
		"\ufeffname: BOM workflow\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: echo ok\n")
	// A literal name.
	mustWrite(".github/workflows/named.yml",
		"name: Named\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")
	problems, err := workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none (the BOM name is present)", problems)
	}

	// A missing name.
	mustWrite(".github/workflows/nameless.yml",
		"on:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")
	problems, err = workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "nameless.yml") {
		t.Fatalf("problems = %v, want nameless.yml", problems)
	}

	// A runtime name is refused rather than compared.
	mustWrite(".github/workflows/runtime.yml",
		"name: ${{ github.event_name }}\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: echo ok\n")
	problems, err = workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 {
		t.Fatalf("problems = %v, want nameless and runtime", problems)
	}

	// A shared name is reported once, naming both files.
	mustWrite(".github/workflows/twin.yml",
		"name: Named\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")
	problems, err = workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	var shared bool
	for _, problem := range problems {
		if strings.Contains(problem, "`Named`") && strings.Contains(problem, "named.yml") &&
			strings.Contains(problem, "twin.yml") {
			shared = true
		}
	}
	if !shared {
		t.Fatalf("a shared name was not reported naming both files: %v", problems)
	}
}

// A `name:` inside a job or a step is not the workflow's name.
func TestWorkflowNameIgnoresNestedNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "on:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n" +
		"    steps:\n      - name: only a step name\n        run: echo ok\n"
	if err := os.WriteFile(filepath.Join(dir, "nested.yml"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	problems, err := workflowNameProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "nested.yml") {
		t.Fatalf("problems = %v, want nested.yml reported as nameless", problems)
	}
}
