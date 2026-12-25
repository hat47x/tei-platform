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

// Every `-run` pattern a workflow passes to `go test` must select at least one
// test that exists in the repository.
//
// A rename that forgets the workflow leaves the pattern matching nothing. Go
// then runs a package with no selected test, reports `ok`, and the job stays
// green while the test it was written for never runs. The repository already
// checks that a package a job tests appears in its paths (#6320's family) and
// that the names a job requires exist; this check closes the remaining side:
// the selection patterns themselves stay meaningful after renames.
//
// Measured on 2026-12-12: 104 patterns, none stale, so this check holds no
// baseline and fails on the first pattern that selects nothing.

// runPatternRe captures the argument of a `-run` flag.
var runPatternRe = regexp.MustCompile(`-run '([^']*)'`)

// multilineTestFuncStartRe finds a top-level test declaration anywhere in a
// file. The shared testFuncStartRe anchors at the start of the input, which is
// right when it is applied line by line and wrong when it is applied to a whole
// file, so this one carries the multiline flag.
var multilineTestFuncStartRe = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

// topLevelTestNames returns every top-level test function name in the repository.
func topLevelTestNames(root string) (map[string]bool, error) {
	return cachedTopLevelTestNames(root)
}

func scanTopLevelTestNames(root string) (map[string]bool, error) {
	// Retained as the direct scanner for fixture-specific comparisons.
	names := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		text, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		for _, m := range multilineTestFuncStartRe.FindAllStringSubmatch(string(text), -1) {
			names[m[1]] = true
		}
		return nil
	})
	return names, err
}

// TestWorkflowRunPatternsSelectAnExistingTest reports every `-run` pattern that
// matches no test in the repository.
func TestWorkflowRunPatternsSelectAnExistingTest(t *testing.T) {
	root := filepath.Join("..", "..")
	names, err := topLevelTestNames(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no test names found; the check would pass without reading any")
	}

	patterns := 0
	var violations []string
	for _, workflow := range readWorkflows(t, root) {
		for _, m := range runPatternRe.FindAllStringSubmatch(workflow.text, -1) {
			patterns++
			pattern := m[1]
			compiled, compileErr := regexp.Compile(pattern)
			if compileErr != nil {
				// `go test` would fail on the same input; the workflow's own
				// run reports it, so this check does not guess.
				continue
			}
			if matchesAnyTest(compiled, names) {
				continue
			}
			// A pattern naming a subtest selects the parent test: judge the
			// text before the first slash.
			if head, _, found := strings.Cut(pattern, "/"); found {
				if headCompiled, headErr := regexp.Compile(head); headErr == nil {
					if matchesAnyTest(headCompiled, names) {
						continue
					}
				}
			}
			violations = append(violations, fmt.Sprintf(
				"%s: -run '%s' selects no test in the repository; a rename left the workflow behind",
				workflow.name, pattern))
		}
	}
	if patterns == 0 {
		t.Fatal("no -run pattern found; the check would pass without reading any")
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("%d -run patterns select no existing test:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// matchesAnyTest reports whether pattern matches a top-level test name.
func matchesAnyTest(pattern *regexp.Regexp, names map[string]bool) bool {
	for name := range names {
		if pattern.MatchString(name) {
			return true
		}
	}
	return false
}
