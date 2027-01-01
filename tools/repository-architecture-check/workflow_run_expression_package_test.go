package architecturecheck

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// A `-run` selects tests out of the packages its own `go test` invocation runs.
// A pattern may match a test that exists somewhere in the repository and still
// select nothing, when that test is declared in another package:
//
//	go test ./cmd/tei/ -run '^TestTheRealWorkspaceIsDrawnAtThePlacedPoints$|^TestEveryDeclaredLossCodeIsReachableByConstruction$'
//
// The first name lives in ./cmd/tei/ and runs; the second lives in
// ./internal/graphview/ and the invocation never loads that package, so the
// pattern selects nothing there. Go then reports `ok` for the package, the job
// stays green, and the second test never runs.
//
// The check beside this file closes the same gap for names a workflow requires
// (workflow_required_run_package_test.go). Measured on #8723 (2026-12-13):
// three `internal/graphview` names were appended to the ./cmd/tei/ -run, so the
// required gate failed with "required test did not PASS" while the names were
// selected nowhere. This check reports the shape without waiting for a
// `required` list: a `-run` expression whose every matched test is declared
// outside the invocation's packages selects nothing and is dead weight at best.
//
// Whole-module invocations (`./...`) load every package, so their patterns are
// judged against the whole repository; a `./a/...` invocation loads every
// package under a. A workflow that runs a package whole without `-run` is not
// judged here (nothing is selected by name).
//
// A pattern no test in the repository matches is reported by
// TestWorkflowRunPatternsSelectAnExistingTest; this check only judges patterns
// that do match something.

func TestWorkflowRunPatternsSelectTestsInThePackagesTheyRun(t *testing.T) {
	root := filepath.Join("..", "..")
	byDir := testNamesByDir(t, root)

	var violations []string
	checked := 0
	for _, workflow := range readWorkflows(t, root) {
		for _, invocation := range workflowGoTestInvocations(workflow.text) {
			if len(invocation.packages) == 0 {
				// A step that changes directory and then runs `go test` with
				// no package argument tests the package of that directory,
				// which this check cannot resolve from the workflow text.
				// Such a `-run` is skipped rather than reported against the
				// wrong packages.
				continue
			}
			for _, expression := range invocation.run {
				matched := matchedTestsAnywhere(byDir, expression)
				if len(matched) == 0 {
					// Reported by the sibling check as a pattern that
					// selects nothing at all.
					continue
				}
				checked++
				// A `-run` pattern may be shared by several invocations: a
				// workflow that runs three `go test ./pkg` lines with the
				// same `-run '^A$|^B$|^C$'` relies on each invocation loading
				// the package that declares the names it means. That is
				// legitimate; Go ignores names that do not match. What is
				// not legitimate is an invocation whose pattern matches
				// nothing in the packages it runs, because then the line
				// executes no test at all while the job stays green.
				if anyMatchedTestDeclaredIn(invocation.packages, byDir, matched) {
					continue
				}
				violations = append(violations, fmt.Sprintf(
					"%s runs %s with a -run that matches only tests declared outside those packages (%s); the invocation loads no package that declares one, so the line runs no test and the job stays green",
					workflow.name, strings.Join(invocation.packages, " "), strings.Join(matched, ", ")))
			}
		}
	}
	if checked == 0 {
		t.Fatal("read no -run expression that matches a test; the check would pass without judging any invocation")
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("%d -run expressions match only tests declared outside the packages their invocation runs:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// matchedTestsAnywhere returns every test function of the repository the
// expression matches, sorted.
func matchedTestsAnywhere(byDir map[string]map[string]bool, expression interface{ MatchString(string) bool }) []string {
	var matched []string
	for _, names := range byDir {
		for name := range names {
			if expression.MatchString(name) {
				matched = append(matched, name)
			}
		}
	}
	sort.Strings(matched)
	return matched
}

// anyMatchedTestDeclaredIn reports whether one of the matched tests is declared
// in a package the invocation runs.
func anyMatchedTestDeclaredIn(packages []string, byDir map[string]map[string]bool, matched []string) bool {
	for _, name := range matched {
		dirs := dirsDeclaringTest(byDir, name)
		if invocationCoversAnyDir(packages, dirs) {
			return true
		}
	}
	return false
}
