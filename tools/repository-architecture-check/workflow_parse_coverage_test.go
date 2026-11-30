// This file checks that every workflow is either inspected by the trigger
// parser or registered as one it cannot read.
//
// Four checks read `.github/workflows/*.yml` through parseWorkflowTriggers
// (workflow_paths_test.go, workflow_paths_exist_test.go, and the two required-*
// checks added in #6289 and #6301). All four skip a workflow they cannot parse:
// the path checks `continue` on the error, and the required-* checks read the
// empty trigger list as "no paths filter", which means "starts on every
// change". Nothing states which workflows were actually inspected, so a
// workflow written in a form the parser does not read (`on: [push]`, a quoted
// `on:`, `paths-ignore`) is unguarded while every check stays green.
//
// This check makes that loud: a workflow the parser cannot read must be named
// in workflowParseSkippedAllowed with the reason it is deferred, and the number
// of workflows the parser did read may not drop below a pinned floor (a parser
// change that stops reading everything would otherwise pass quietly).
package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// workflowParseSkippedAllowed names the workflows whose `on:` block this parser
// cannot read. Each entry needs a reason; an entry whose workflow now parses is
// stale and must be removed. It is empty: all 98 workflows parse today
// (measured 2026-11-30), so the list exists to keep a new unwritten form from
// hiding.
var workflowParseSkippedAllowed = map[string]string{}

// workflowParseFloor is the number of `*.yml` workflows the parser must still
// read. It is today's count: it may rise as workflows are added, but a change
// that makes the parser read fewer must lower this number in the same change.
const workflowParseFloor = 98

// workflowParseResult is what one workflow yielded to the parser.
type workflowParseResult struct {
	name   string
	parsed bool
	err    error
}

// parseAllWorkflows reads every workflow and records whether the trigger parser
// could read it.
func parseAllWorkflows(root string) ([]workflowParseResult, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var results []workflowParseResult
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		// parseWorkflowTriggers normalizes CRLF itself.
		_, parseErr := parseWorkflowTriggers(string(raw))
		results = append(results, workflowParseResult{
			name:   filepath.Base(path),
			parsed: parseErr == nil,
			err:    parseErr,
		})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].name < results[j].name })
	return results, nil
}

// workflowParseProblemsWith returns one message per way the parse coverage is
// incomplete or stale. The floor and the allowlist are parameters so a fixture
// can pin what it is actually testing.
func workflowParseProblemsWith(root string, floor int, allowed map[string]string) ([]string, error) {
	results, err := parseAllWorkflows(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	parsed := 0
	parsedByName := map[string]bool{}
	for _, result := range results {
		if result.parsed {
			parsed++
		}
		parsedByName[result.name] = result.parsed
	}
	if parsed < floor {
		problems = append(problems, fmt.Sprintf(
			"only %d of %d workflows parse; the floor is %d. A parser change that reads fewer workflows must lower workflowParseFloor in the same change",
			parsed, len(results), floor))
	}
	for _, result := range results {
		if result.parsed {
			continue
		}
		reason, ok := allowed[result.name]
		if !ok {
			problems = append(problems, fmt.Sprintf(
				"%s: the trigger parser cannot read its on: block (%v); teach the parser the form it uses, or register the file in workflowParseSkippedAllowed with the reason it is deferred",
				result.name, result.err))
			continue
		}
		if strings.TrimSpace(reason) == "" {
			problems = append(problems, fmt.Sprintf("%s: registered in workflowParseSkippedAllowed with no reason", result.name))
		}
	}
	for name := range allowed {
		if parsedByName[name] {
			problems = append(problems, fmt.Sprintf(
				"%s: registered in workflowParseSkippedAllowed but now parses; remove the entry", name))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// workflowParseProblems is workflowParseProblemsWith for the real repository.
func workflowParseProblems(root string) ([]string, error) {
	return workflowParseProblemsWith(root, workflowParseFloor, workflowParseSkippedAllowed)
}

// TestEveryWorkflowIsParsedOrRegistered reports a workflow the trigger parser
// cannot read without it being registered, and a parse coverage that fell.
func TestEveryWorkflowIsParsedOrRegistered(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := workflowParseProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("workflow の on: を読めないまま検査対象から外れています:\n%s\n"+
			"解析できる形へ直すか、workflowParseSkippedAllowed に理由を書いて登録してください。",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shape it was written for: a workflow whose `on:`
// block the parser cannot read, with no registration.
func TestWorkflowParseCoverageDetectsAnUnreadableWorkflow(t *testing.T) {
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
	// The streaming form the parser reads.
	mustWrite(".github/workflows/readable.yml",
		"name: readable\non:\n  pull_request:\n    paths:\n      - 'cmd/tei/**'\n"+
			"jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")
	// The inline `on:` form it does not read: no `line == "on:"` match.
	mustWrite(".github/workflows/unreadable.yml",
		"name: unreadable\non: [push]\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: echo ok\n")

	// Floor 1 of 2: the coverage problem is reported separately, so the test
	// can tell the two messages apart.
	problems, err := workflowParseProblemsWith(root, 1, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	var unreadableReported, coverageReported bool
	for _, problem := range problems {
		if strings.Contains(problem, "unreadable.yml") && strings.Contains(problem, "cannot read") {
			unreadableReported = true
		}
		if strings.Contains(problem, "the floor is 1") {
			coverageReported = true
		}
	}
	if !unreadableReported {
		t.Fatalf("the unreadable workflow was not reported: %v", problems)
	}
	if coverageReported {
		t.Fatalf("one of two workflows parses, so the coverage floor was not met: %v", problems)
	}

	// Registering it silences the unreadable message; a registered workflow
	// that parses is the reverse (stale) case, so raise the floor and confirm
	// the registration is not reported for being unreadable.
	problems, err = workflowParseProblemsWith(root, 1, map[string]string{
		"unreadable.yml": "fixture: the parser does not read the inline on: form",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		if strings.Contains(problem, "unreadable.yml") {
			t.Fatalf("a registered workflow was still reported: %v", problems)
		}
	}

	// A registration for a workflow that does parse is stale.
	problems, err = workflowParseProblemsWith(root, 1, map[string]string{
		"readable.yml": "fixture: this one parses, so the entry is stale",
	})
	if err != nil {
		t.Fatal(err)
	}
	var staleReported bool
	for _, problem := range problems {
		if strings.Contains(problem, "readable.yml") && strings.Contains(problem, "remove the entry") {
			staleReported = true
		}
	}
	if !staleReported {
		t.Fatalf("a stale registration was not reported: %v", problems)
	}
}

// The pinned floor must match the repository it guards: a check that measures
// nothing because the parser broke everything has to fail.
func TestWorkflowParseFloorMatchesTheRepository(t *testing.T) {
	root := filepath.Join("..", "..")
	results, err := parseAllWorkflows(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) < workflowParseFloor {
		t.Fatalf("the repository has %d workflows but the floor is %d; the floor must not be larger than the repository",
			len(results), workflowParseFloor)
	}
}
