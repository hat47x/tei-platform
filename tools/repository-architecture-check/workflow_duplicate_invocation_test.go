package architecturecheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A go test invocation appears once per workload in a workflow. When the same
// test is started by two invocations, it runs twice, and every receipt a job
// counts by grepping the log doubles.
//
// Measured: a merge of two branches that had both edited the same `go test -run`
// line left **both** versions of the line in place. CI then reported
//
//	Chrome DOM receipts: 12; expected six
//
// because the before/after × three-orders test ran twice — 6 receipts became 12.
// Nothing in the repository noticed; the failure was found only by reading the
// CI log, and it presented as "the test is flaky" rather than "the workflow says
// the same thing twice".
//
// This check reads the workflow files and reports a test that more than one
// `-run` regex selects. It reads text, not results: it cannot tell whether the
// test passed, only that it is asked for twice.

// goTestInvocationRe finds `go test ... -run '...'` arguments on one line. A
// command may continue past a trailing backslash, but the `-run` argument itself
// sits on one line in every workflow this repository has, and a wrapped one
// would simply not be counted here.
var goTestInvocationRe = regexp.MustCompile(`go test[^\n]*?-run '([^']*)'`)

// TestNoTestIsStartedByTwoInvocations fixes that a test is selected by at most
// one `-run` in one workflow file.
func TestNoTestIsStartedByTwoInvocations(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(body), "\r\n", "\n")

		// Map each selected test name to the invocations that select it.
		selectedBy := map[string][]int{}
		for i, invocation := range goTestInvocationRe.FindAllStringSubmatch(text, -1) {
			for _, name := range runNamesIn(invocation[1]) {
				selectedBy[name] = append(selectedBy[name], i+1)
			}
		}
		var duplicated []string
		for testName, invocations := range selectedBy {
			if len(invocations) > 1 {
				duplicated = append(duplicated, testName)
			}
		}
		if len(duplicated) == 0 {
			continue
		}
		for _, testName := range duplicated {
			t.Errorf("%s starts %s from %d -run expressions (%v); a test selected twice runs twice and doubles every receipt the job counts",
				name, testName, len(selectedBy[testName]), selectedBy[testName])
		}
	}
}

// runNamesIn returns the anchored test names inside one -run argument, in the
// same way the existing checks read them.
func runNamesIn(regex string) []string {
	var out []string
	for _, match := range runNameRe.FindAllStringSubmatch(regex, -1) {
		out = append(out, match[1])
	}
	return out
}
