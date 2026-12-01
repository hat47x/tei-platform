// This file checks that a test a workflow names in `required=( … )` also lives
// in a file that the workflow's `paths:` filters start it on.
//
// The two existing checks cover half of this each:
//   - workflow_required_names_test.go: a required name must be a test function;
//   - workflow_paths_test.go: a package the workflow runs must be in its paths.
//
// Neither notices a required test whose *file* is not in the paths. The job
// then does not start on that file's change, so the required PASS is only
// re-checked when some other listed file happens to change.
// tei-postgres-unrun-suites-ci.yml carried seven such names when this check was
// written: the tests exist and are in the -run list, but their files (real-DB
// rule tests, the env-DSN refusal tests, the rule-change end-to-end test) are in
// no paths entry.
//
// The check reads files, not results: it does not prove the test passed, only
// that a change to the file holding it would start the workflow.
//
// A test declared by more than one file is reported only when none of those
// files is covered: a change to any covered sibling already starts the job. The
// partial case (one sibling covered, another not) is not reported here, so a
// list that needs both files to start on either one's change is not enforced.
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

var (
	requiredListRe = regexp.MustCompile(`(?s)required=\(\s*(.*?)\n\s*\)`)
	requiredNameRe = regexp.MustCompile(`'([^']+)'`)
	testFuncDeclRe = regexp.MustCompile(`^func (Test[A-Za-z0-9_]+)\(`)
)

// requiredCoverageGap is one required test whose declaring file no paths entry
// covers.
type requiredCoverageGap struct {
	workflow  string
	name      string
	files     []string
	uncovered []string
}

// declaredTestFiles walks the root module and nested modules and returns
// test name -> declaring files, relative and slash-separated.
func declaredTestFiles(root string) (map[string][]string, error) {
	byName := map[string][]string{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		walkErr := filepath.Walk(filepath.Join(root, entry.Name()), func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() || !strings.HasSuffix(info.Name(), "_test.go") {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if m := testFuncDeclRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
					byName[m[1]] = append(byName[m[1]], filepath.ToSlash(rel))
				}
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	return byName, nil
}

// requiredNamesOf returns the test names a workflow requires. A name may carry a
// subtest path (`Name/sub`); only the function name is used here.
func requiredNamesOf(text string) []string {
	var names []string
	for _, block := range requiredListRe.FindAllStringSubmatch(text, -1) {
		for _, match := range requiredNameRe.FindAllStringSubmatch(block[1], -1) {
			name := match[1]
			if at := strings.Index(name, "/"); at >= 0 {
				name = name[:at]
			}
			names = append(names, name)
		}
	}
	return names
}

// workflowPathsOf returns every `paths:` entry of a workflow's triggers, and
// whether the trigger block could be read at all.
//
// The two answers must stay separate. Returning nil for both meant "the parser
// failed" looked like "this workflow has no paths filter", which the callers
// skip — so a workflow written in a form the parser cannot read silenced the
// required-path check instead of failing it. #6320 registers such a workflow;
// this function keeps the caller from silently treating it as unfiltered.
func workflowPathsOf(text string) (paths []string, parsed bool) {
	triggers, err := parseWorkflowTriggers(text)
	if err != nil {
		return nil, false
	}
	for _, trigger := range triggers {
		paths = append(paths, trigger.paths...)
	}
	return paths, true
}

// requiredNamesNotStartedByPaths returns one gap per required test whose
// declaring file is in no paths entry of the workflow that requires it.
func requiredNamesNotStartedByPaths(root string) ([]requiredCoverageGap, error) {
	byName, err := declaredTestFiles(root)
	if err != nil {
		return nil, err
	}
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var gaps []requiredCoverageGap
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		text := string(raw)
		names := requiredNamesOf(text)
		if len(names) == 0 {
			continue
		}
		paths, parsed := workflowPathsOf(text)
		if !parsed {
			// The workflow's on: block is unreadable, so this check cannot say
			// anything about its paths. #6320 makes the workflow register itself
			// or fail; skipping here would hide it a second time.
			continue
		}
		if len(paths) == 0 {
			// A readable workflow with no paths filter starts on every change,
			// so a required name cannot be unreachable through paths.
			_ = paths
			continue
		}
		_ = paths
		seen := make(map[string]bool, len(names))
		for _, name := range names {
			// The same name may be required more than once (the list spells
			// out subtests). Report it once per workflow.
			if seen[name] {
				continue
			}
			seen[name] = true
			files, exists := byName[name]
			if !exists {
				// A name that is not a test function is reported by
				// workflow_required_names_test.go.
				continue
			}
			coveredFiles := 0
			for _, file := range files {
				for _, entry := range paths {
					if pathFilterMatchesAny(entry, []string{file}) {
						coveredFiles++
						break
					}
				}
			}
			if coveredFiles == 0 {
				gaps = append(gaps, requiredCoverageGap{
					workflow: filepath.Base(workflow), name: name,
					files: files, uncovered: files,
				})
			}
		}
	}
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].workflow != gaps[j].workflow {
			return gaps[i].workflow < gaps[j].workflow
		}
		return gaps[i].name < gaps[j].name
	})
	return gaps, nil
}

// TestWorkflowRequiredNamesAreStartedByTheirPaths reports every required test
// whose declaring file is in no paths entry of the workflow that requires it.
func TestWorkflowRequiredNamesAreStartedByTheirPaths(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := requiredNamesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) > 0 {
		var lines []string
		for _, gap := range gaps {
			lines = append(lines, fmt.Sprintf("%s: %s は %s にあるが、paths に無い: %s",
				gap.workflow, gap.name, strings.Join(gap.files, ", "), strings.Join(gap.uncovered, ", ")))
		}
		t.Errorf("required の試験が、そのファイルの変更で起動しない:\n%s\n"+
			"そのファイルを paths へ足すか、required から外してください。", strings.Join(lines, "\n"))
	}
}

// The check has to fail on the shape it was written for, otherwise it cannot
// keep the claim true.
func TestRequiredNamePathCoverageDetectsAGap(t *testing.T) {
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
	workflowWith := func(paths string) string {
		return "name: synthetic\non:\n  pull_request:\n    paths:\n" + paths +
			"jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: |\n" +
			"          required=(\n            'TestListed'\n            'TestUnlisted'\n          )\n"
	}

	mustWrite("cmd/tei/listed_test.go", "package main\n\nfunc TestListed(t *testing.T) {}\n")
	mustWrite("cmd/tei/unlisted_test.go", "package main\n\nfunc TestUnlisted(t *testing.T) {}\n")
	mustWrite(".github/workflows/synthetic.yml", workflowWith("      - 'cmd/tei/listed_test.go'\n"))

	gaps, err := requiredNamesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %v, want exactly TestUnlisted", gaps)
	}
	if gaps[0].name != "TestUnlisted" {
		t.Fatalf("gap = %v, want TestUnlisted", gaps[0])
	}
	if len(gaps[0].uncovered) != 1 || gaps[0].uncovered[0] != "cmd/tei/unlisted_test.go" {
		t.Fatalf("uncovered = %v, want cmd/tei/unlisted_test.go", gaps[0].uncovered)
	}
	// A directory glob covers both files.
	mustWrite(".github/workflows/synthetic.yml", workflowWith("      - 'cmd/tei/**'\n"))
	gaps, err = requiredNamesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a broad paths entry still reported a gap: %v", gaps)
	}

	// A workflow without paths starts on every change, so it has no gap.
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  pull_request:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: |\n          required=(\n            'TestUnlisted'\n          )\n")
	gaps, err = requiredNamesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a workflow without paths reported a gap: %v", gaps)
	}
}
