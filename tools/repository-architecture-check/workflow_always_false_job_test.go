// This file checks that a job GitHub can never run is registered with a reason.
//
// `if: ${{ false }}` (or `if: false`) makes a job evaluate to false for every
// event. GitHub creates the run, reports it as successful, and allocates no
// runner: the job's steps never execute. Nothing else in this package notices,
// because the rest of the checks read text (paths, `-run`, required names) and a
// workflow that never runs still answers every one of those questions.
//
// The repository has one such job on purpose: knowledge-portability-reference-evidence.yml
// keeps its job disabled after the 2026-09-22 Actions monthly-usage pause, so an
// accidental dispatch cannot consume hosted-runner time; the same verification
// stays runnable locally through its script. A deliberate pause and a forgotten
// `false` look identical in the file, so the check requires the reason to be
// written down here rather than inferred.
//
// The check reads the workflow text. It does not evaluate expressions, so a
// condition that is false for a subtler reason (`if: github.event_name == 'x'`
// with no such event) is not reported.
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

// alwaysFalseJobRe finds a job condition that is a literal false, in either of
// the forms a workflow writes.
var alwaysFalseJobRe = regexp.MustCompile(`^\s+if:\s*(?:\$\{\{\s*(?:false|False|FALSE)\s*\}\}|(?:false|False|FALSE))\s*$`)

// alwaysFalseJobAllowed names the jobs whose `if:` is deliberately false. The
// key is `<workflow file>:<job method>`, and every entry must say why the job
// must not run. An entry whose job is no longer disabled is stale.
var alwaysFalseJobAllowed = map[string]string{
	"knowledge-portability-reference-evidence.yml:verify": "2026-09-22 の GitHub Actions 月次利用枠超過のため、誤って dispatch しても hosted runner を消費しないよう job を停止している。同じ検証は tools/run-knowledge-portability-reference-evidence.sh でローカル実行できる。利用枠が意図的にリセットされ運用が再開されるまで有効",
}

// alwaysFalseJobs returns the `<workflow>:<job>` keys of jobs whose condition is
// a literal false, with the line each was found on.
func alwaysFalseJobs(root string) (map[string]int, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	found := map[string]int{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r", ""), "\n")
		// Track the current job: a job key sits at two-space indentation under
		// `jobs:`; `if:` belongs to it while the indentation stays deeper.
		at := -1
		for i, line := range lines {
			if line == "jobs:" {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		job := ""
		for i := at + 1; i < len(lines); i++ {
			line := lines[i]
			if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if !strings.HasPrefix(line, " ") {
				break // end of the jobs block
			}
			if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") &&
				strings.HasSuffix(strings.TrimSpace(line), ":") {
				job = strings.TrimSuffix(strings.TrimSpace(line), ":")
				continue
			}
			if job == "" {
				continue
			}
			if alwaysFalseJobRe.MatchString(line) {
				found[filepath.Base(path)+":"+job] = i + 1
			}
		}
	}
	return found, nil
}

// alwaysFalseJobProblems returns one message per unregistered or stale entry.
func alwaysFalseJobProblems(root string, allowed map[string]string) ([]string, error) {
	found, err := alwaysFalseJobs(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	for key, line := range found {
		reason, ok := allowed[key]
		if !ok {
			problems = append(problems, fmt.Sprintf(
				"%s:%d: job の if: が常に false。GitHub は runner を割り当てず、run は成功として記録されるので step は一度も走らない。"+
					"意図的な停止なら alwaysFalseJobAllowed に理由を書いて登録し、そうでなければ条件を直す", key, line))
			continue
		}
		if strings.TrimSpace(reason) == "" {
			problems = append(problems, fmt.Sprintf("%s: alwaysFalseJobAllowed に理由が無い", key))
		}
	}
	for key := range allowed {
		if _, ok := found[key]; !ok {
			problems = append(problems, fmt.Sprintf(
				"%s: alwaysFalseJobAllowed に登録されているが、その job は今は無効化されていない。登録を外す", key))
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// TestNoJobIsDisabledWithoutAReason reports a job whose condition is a literal
// false without a written reason, and a registration that no longer applies.
func TestNoJobIsDisabledWithoutAReason(t *testing.T) {
	root := filepath.Join("..", "..")
	problems, err := alwaysFalseJobProblems(root, alwaysFalseJobAllowed)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("走らない job が理由なしで残っています:\n%s", strings.Join(problems, "\n"))
	}
}

// The check has to fail on the shape it was written for: a disabled job with no
// registration, and a registration for a job that is enabled.
func TestDisabledJobDetection(t *testing.T) {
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
	mustWrite(".github/workflows/paused.yml",
		"name: paused\non:\n  workflow_dispatch:\njobs:\n"+
			"  verify:\n    if: ${{ false }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")
	mustWrite(".github/workflows/live.yml",
		"name: live\non:\n  push:\njobs:\n"+
			"  verify:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n")

	problems, err := alwaysFalseJobProblems(root, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "paused.yml:verify") {
		t.Fatalf("problems = %v, want only paused.yml:verify", problems)
	}

	// Registering it silences the report.
	problems, err = alwaysFalseJobProblems(root, map[string]string{
		"paused.yml:verify": "fixture: the job is paused on purpose",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("a registered job was still reported: %v", problems)
	}

	// A registration for an enabled job is stale.
	problems, err = alwaysFalseJobProblems(root, map[string]string{
		"live.yml:verify":   "fixture: this job is not disabled, so the entry is stale",
		"paused.yml:verify": "fixture: paused on purpose",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 || !strings.Contains(problems[0], "live.yml:verify") {
		t.Fatalf("problems = %v, want the stale live.yml:verify entry", problems)
	}
}

// A plain `if: false` without the `${{ }}` wrapper is the same condition, and a
// job in a workflow with no jobs: block is not a job.
func TestDisabledJobFormsAndScope(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "forms.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "name: forms\non:\n  push:\njobs:\n" +
		"  plain:\n    if: false\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n" +
		"  wrapped:\n    if: ${{ false }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n" +
		"  live:\n    if: ${{ github.event_name == 'push' }}\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo ok\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	found, err := alwaysFalseJobs(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("found = %v, want plain and wrapped", found)
	}
	if _, ok := found["forms.yml:plain"]; !ok {
		t.Fatalf("the plain `if: false` job was not found: %v", found)
	}
	if _, ok := found["forms.yml:wrapped"]; !ok {
		t.Fatalf("the wrapped `if: ${{ false }}` job was not found: %v", found)
	}
	if _, ok := found["forms.yml:live"]; ok {
		t.Fatalf("a non-literal condition was reported: %v", found)
	}
}
