// This file checks that a workflow's trigger keys the parser does not read are
// registered with a reason.
//
// parseWorkflowTriggers reads `paths:` only. `paths-ignore:`, `branches-ignore:`
// and `tags-ignore:` narrow a trigger exactly as `paths:` does, and GitHub
// applies `paths-ignore` on its own when `paths` is absent — but the parser
// drops those lines silently. A workflow that uses one therefore reads as a
// workflow whose filter is what it lists under `paths:` (or as no filter at
// all), and every check built on the parsed triggers states something about a
// trigger that is not the real one.
//
// #6320 made an unreadable `on:` block loud; this makes an unread trigger key
// loud. The key is not treated as a path because the checks compare `paths`
// lists: registering the workflow forces the author to say why the dropped key
// does not change what the checks claim.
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

// unreadTriggerKeyRe matches a trigger key under `on:` that this parser does not
// read. The leading whitespace is required: a `paths-ignore` inside a job's
// comment or a script is not a trigger.
var unreadTriggerKeyRe = regexp.MustCompile(`^\s+(paths-ignore|branches-ignore|tags-ignore):`)

// unreadTriggerKeyAllowed names the workflows that use a trigger key this
// parser does not read. Each entry carries the reason the dropped key does not
// change what the paths checks claim. An entry whose workflow no longer uses
// such a key is stale and must be removed.
var unreadTriggerKeyAllowed = map[string]string{
	"tei-dependency-vuln-scan-ci.yml": "its pull_request trigger uses paths-ignore (**.md, plan/**, docs/**) so documentation-only changes do not start the scan, and it lists no paths:. The paths checks compare `go test ./pkg` targets with `paths`, and this workflow runs only govulncheck and npm audit, so no check's claim is about its filter. Registering it keeps the dropped key visible until the parser models paths-ignore",
	"tei-repository-health-ci.yml":    "its pull_request trigger uses paths-ignore (plan/**, docs/**) so plan/documentation-only changes do not occupy the heaviest lane (#7070), and it lists no paths:. The paths checks compare `go test ./pkg` targets and `required=(...)` test names with `paths`; this workflow names no `required=(...)` list and runs `go test ./...` through tools/repository-health-check.sh, so no check makes a claim about its filter. The changes it drops are checked by tei-docs-plan-ci.yml instead, which runs the plan/documentation checks and the public-boundary marker scan. Registering it keeps the dropped key visible until the parser models paths-ignore",
}

// workflowUnreadTriggerKey is one workflow and the unread keys it uses.
type workflowUnreadTriggerKey struct {
	workflow string
	keys     []string
}

// unreadTriggerKeys returns every workflow that uses a trigger key the parser
// does not read, with the keys it uses.
func unreadTriggerKeys(root string) ([]workflowUnreadTriggerKey, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var out []workflowUnreadTriggerKey
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r", "")
		lines := strings.Split(text, "\n")
		// Only the lines inside the `on:` block count: a `paths-ignore` under a
		// step's `with:` is not a trigger.
		start := -1
		for i, line := range lines {
			if line == "on:" {
				start = i
				break
			}
		}
		if start < 0 {
			continue
		}
		end := len(lines)
		for i := start + 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) != "" && !strings.HasPrefix(lines[i], " ") {
				end = i
				break
			}
		}
		seen := map[string]bool{}
		var keys []string
		for i := start + 1; i < end; i++ {
			if m := unreadTriggerKeyRe.FindStringSubmatch(lines[i]); m != nil && !seen[m[1]] {
				seen[m[1]] = true
				keys = append(keys, m[1])
			}
		}
		if len(keys) > 0 {
			sort.Strings(keys)
			out = append(out, workflowUnreadTriggerKey{workflow: filepath.Base(path), keys: keys})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].workflow < out[j].workflow })
	return out, nil
}

// unreadTriggerKeyProblems returns one message per unregistered or stale entry.
func unreadTriggerKeyProblems(root string, allowed map[string]string) ([]string, error) {
	found, err := unreadTriggerKeys(root)
	if err != nil {
		return nil, err
	}
	usesByName := map[string]bool{}
	var problems []string
	for _, use := range found {
		usesByName[use.workflow] = true
		reason, ok := allowed[use.workflow]
		if !ok {
			problems = append(problems, fmt.Sprintf(
				"%s: the trigger parser does not read %s, so the paths checks describe a different trigger than the one that runs; register the workflow in unreadTriggerKeyAllowed with the reason the dropped key does not change their claim, or stop using the key",
				use.workflow, strings.Join(use.keys, ", ")))
			continue
		}
		if strings.TrimSpace(reason) == "" {
			problems = append(problems, fmt.Sprintf("%s: registered in unreadTriggerKeyAllowed with no reason", use.workflow))
		}
	}
	for name := range allowed {
		if !usesByName[name] {
			problems = append(problems, fmt.Sprintf(
				"%s: registered in unreadTriggerKeyAllowed but uses no unread key now; remove the entry", name))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// TestUnreadTriggerKeysAreRegistered reports a workflow that narrows a trigger
// with a key the parser does not read, without registering it.
func TestUnreadTriggerKeysAreRegistered(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := unreadTriggerKeyProblems(root, unreadTriggerKeyAllowed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("on: 配下の paths-ignore 等を解析が読まず、paths 検査は別のトリガを説明しています:\n%s",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shape it was written for: a workflow that narrows
// its trigger with paths-ignore and is not registered.
func TestUnreadTriggerKeyDetectsAnUnregisteredWorkflow(t *testing.T) {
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
	mustWrite(".github/workflows/narrows.yml",
		"name: narrows\non:\n  pull_request:\n    paths:\n      - 'cmd/tei/**'\n"+
			"    paths-ignore:\n      - 'docs/**'\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: echo ok\n")
	mustWrite(".github/workflows/plain.yml",
		"name: plain\non:\n  pull_request:\n    paths:\n      - 'cmd/tei/**'\n"+
			"jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")

	problems, err := unreadTriggerKeyProblems(root, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "narrows.yml") {
		t.Fatalf("problems = %v, want exactly narrows.yml", problems)
	}
	if !strings.Contains(problems[0], "paths-ignore") {
		t.Fatalf("the report does not name the unread key: %v", problems)
	}

	// Registering it silences the report.
	problems, err = unreadTriggerKeyProblems(root, map[string]string{
		"narrows.yml": "fixture: the ignore list does not change what this fixture asserts",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a registered workflow was still reported: %v", problems)
	}

	// A registration for a workflow that uses no unread key is stale. narrows.yml
	// is unregistered in this map, so two problems are expected: the unregistered
	// workflow and the stale entry.
	problems, err = unreadTriggerKeyProblems(root, map[string]string{
		"plain.yml": "fixture: this one uses only paths:, so the entry is stale",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 {
		t.Fatalf("problems = %v, want the unregistered narrows.yml and the stale plain.yml", problems)
	}
	var stalePlain bool
	for _, problem := range problems {
		if strings.Contains(problem, "plain.yml") && strings.Contains(problem, "remove the entry") {
			stalePlain = true
		}
	}
	if !stalePlain {
		t.Fatalf("the stale plain.yml entry was not reported: %v", problems)
	}
}

// A key under a step, not under `on:`, is not a trigger and must not be read as
// one.
func TestAKeyOutsideTheOnBlockIsNotATrigger(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "step-key.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name: step-key\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n" +
		"    steps:\n      - name: notes\n        run: |\n          echo paths-ignore: not-a-trigger\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := unreadTriggerKeys(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("a key outside the on: block was read as a trigger: %v", found)
	}
}
