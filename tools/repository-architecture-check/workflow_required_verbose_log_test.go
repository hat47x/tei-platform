// This file checks that a job which asserts `--- PASS: <name> (` for a required
// test actually captures that test's verbose output in the log it greps.
//
// The required loop reads one job log:
//
//	go test -count=1 -v -run '...' ./pkg | tee -a "$log"
//	...
//	grep -Eq -- "... --- PASS: ${name} \(" "$log"
//
// Two things have to hold for the assertion to be meaningful:
//
//   - the `go test` that runs the test must be verbose (`-v`); without it go
//     test prints no `--- PASS:` line at all, so no name can ever match;
//   - that command's output must reach the log the loop greps; otherwise the
//     line exists on stdout and the grep reads a file without it.
//
// Neither was checked. A required test whose command lacks `-v` makes the job
// fail every time with "required test did not PASS", which reads like a broken
// test rather than a broken invocation.
//
// The check reads the workflow text and one level of the job's shell
// assignments (so `log="$RUNNER_TEMP/go-test.log"` and `tee "$RUNNER_TEMP/..."`
// are recognised as the same file). It does not run the workflow.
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
	// assertionLogRe finds the log file a required loop greps: the quoted
	// `$NAME` after the PASS pattern.
	assertionLogRe = regexp.MustCompile(`grep[^\n]*--- PASS[^\n]*"\$([A-Za-z0-9_]+)"`)
	// logAssignmentRe catches one `NAME=value` assignment per line, so the name
	// and the value can be split without guessing where the value ends.
	logAssignmentRe = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9_]+)=(.+?)\s*$`)
	// teeTargetRe captures the file a tee writes: `tee "$path"` or `tee -a`.
	teeTargetRe = regexp.MustCompile(`tee(?:\s+-a)?\s+("[^"]*"|'[^']*'|\$[A-Za-z0-9_{}]+(?:/[A-Za-z0-9_.-]+)*)`)
)

// requiredCaptureGap is one required test whose go test command either prints
// no PASS lines or does not append them to the asserted log.
type requiredCaptureGap struct {
	workflow string
	job      string
	name     string
	log      string
	problem  string
	command  string
}

// requiredNamesInJob returns the plain test function names in a job's required
// lists, deduplicated.
func requiredNamesInJob(body string) []string {
	seen := map[string]bool{}
	var names []string
	for _, block := range requiredBlockInJobRe.FindAllStringSubmatch(body, -1) {
		for _, match := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(block[1], -1) {
			name := match[1]
			if at := strings.Index(name, "/"); at >= 0 {
				name = name[:at]
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// commandCoversPackage reports whether a joined go test command runs the package
// target. A `./pkg/...` argument covers packages below it; a bare `./pkg` does
// not.
func commandCoversPackage(command, target string) bool {
	for _, m := range jobPackageArgRe.FindAllStringSubmatch(command, -1) {
		raw := strings.TrimSuffix(m[1], "/")
		subtree := strings.HasSuffix(raw, "...")
		p := strings.TrimSuffix(strings.TrimSuffix(raw, "..."), "/")
		if p == "" {
			continue
		}
		if p == target || (subtree && strings.HasPrefix(target, p+"/")) {
			return true
		}
	}
	return false
}

// commandIsVerbose reports whether a go test command prints PASS lines. The flag
// has to be a separate argument: `-v` inside a `-run` pattern is not the flag.
func commandIsVerbose(command string) bool {
	return regexp.MustCompile(`(?:^|\s)-v(?:\s|$)`).MatchString(strings.TrimSpace(command))
}

// shellAssignments maps a job's `NAME=value` assignments to their raw values.
// The required loop often assigns a temporary file to `$log` and tees to that
// same path spelled out, so comparing the two spellings as plain text reports a
// false gap. Expanding one level of variables makes both one path.
func shellAssignments(body string) map[string]string {
	values := map[string]string{}
	for _, m := range logAssignmentRe.FindAllStringSubmatch(body, -1) {
		raw := strings.Trim(m[2], "\"'")
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "${"), "}")
		raw = strings.TrimPrefix(raw, "$")
		// A shell assignment's value is a path or a flag, never a YAML key such
		// as `required=(` and never a sentence.
		if m[1] == "" || raw == "" || strings.ContainsAny(raw, "= (") || strings.Contains(raw, " ") {
			continue
		}
		values[m[1]] = raw
	}
	return values
}

// expandShellVars replaces `$NAME` and `${NAME}` with the job's assignment
// value. Two passes resolve a value that names another variable
// (`log="$RUNNER_TEMP/x"`).
func expandShellVars(text string, values map[string]string) string {
	for pass := 0; pass < 2; pass++ {
		for name, value := range values {
			text = strings.ReplaceAll(text, "${"+name+"}", value)
			text = strings.ReplaceAll(text, "$"+name, value)
		}
	}
	return text
}

// commandAppendsToLog reports whether a command pipes to tee writing the same
// file the assertion greps, after expanding the job's shell assignments.
func commandAppendsToLog(command, logName string, values map[string]string) bool {
	want := canonicalShellPath(expandShellVars("$"+logName, values))
	for _, m := range teeTargetRe.FindAllStringSubmatch(command, -1) {
		target := canonicalShellPath(expandShellVars(strings.Trim(m[1], "\"'"), values))
		if target == want {
			return true
		}
	}
	return false
}

// canonicalShellPath removes the variable sigils from a shell path so two
// spellings of one file compare equal: `$log` resolves to `RUNNER_TEMP/x`
// while the tee target keeps `$RUNNER_TEMP/x`, and both are that file.
func canonicalShellPath(path string) string {
	path = strings.ReplaceAll(path, "${", "")
	path = strings.ReplaceAll(path, "}", "")
	path = strings.ReplaceAll(path, "$", "")
	return strings.TrimSpace(path)
}

// requiredCaptureGaps returns every required test whose covering go test
// commands all fail to land their verbose output in the asserted log.
func requiredCaptureGaps(root string) ([]requiredCaptureGap, error) {
	byPackage, err := testNamesByPackage(root)
	if err != nil {
		return nil, err
	}
	packagesOfName := map[string][]string{}
	for pkg, names := range byPackage {
		for name := range names {
			packagesOfName[name] = append(packagesOfName[name], pkg)
		}
	}
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var gaps []requiredCaptureGap
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r", "")
		for _, job := range jobsOf(text) {
			if len(requiredBlockInJobRe.FindAllStringSubmatch(job.body, -1)) == 0 {
				continue
			}
			names := requiredNamesInJob(job.body)
			joined := joinedCommandLines(job.body)
			assignments := shellAssignments(job.body)
			logName := ""
			if m := assertionLogRe.FindStringSubmatch(joined); m != nil {
				logName = m[1]
			}
			var commands []string
			for _, m := range goTestCommandInJobRe.FindAllString(joined, -1) {
				commands = append(commands, m)
			}
			for _, name := range names {
				packages, exists := packagesOfName[name]
				if !exists {
					continue // reported by workflow_required_names_test.go
				}
				var covering []string
				for _, command := range commands {
					for _, pkg := range packages {
						if commandCoversPackage(command, pkg) {
							covering = append(covering, command)
							break
						}
					}
				}
				if len(covering) == 0 {
					continue // reported by workflow_required_run_in_job_test.go
				}
				captured := false
				problem := "the go test command that runs it is not -v, so it prints no --- PASS line"
				notAppended := ""
				for _, command := range covering {
					if !commandIsVerbose(command) {
						continue
					}
					if logName != "" && !commandAppendsToLog(command, logName, assignments) {
						if notAppended == "" {
							notAppended = command
						}
						continue
					}
					if logName == "" {
						// The assertion's log file could not be named from the
						// grep, so the only thing this check can still see is
						// whether the command pipes anywhere. Accepting a tee
						// here is weaker than the named-log case; the file says
						// so rather than passing silently.
						if !strings.Contains(command, "tee") {
							continue
						}
					}
					captured = true
					break
				}
				if captured {
					continue
				}
				if notAppended != "" {
					problem = fmt.Sprintf("its verbose output does not reach the asserted log $%s", logName)
				}
				gaps = append(gaps, requiredCaptureGap{
					workflow: filepath.Base(workflow), job: job.name, name: name,
					log: logName, problem: problem, command: covering[0],
				})
			}
		}
	}
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].workflow != gaps[j].workflow {
			return gaps[i].workflow < gaps[j].workflow
		}
		if gaps[i].job != gaps[j].job {
			return gaps[i].job < gaps[j].job
		}
		return gaps[i].name < gaps[j].name
	})
	return gaps, nil
}

// TestRequiredTestsAreCapturedInTheAssertedLog reports a required test whose
// verbose output never reaches the log the assertion greps.
func TestRequiredTestsAreCapturedInTheAssertedLog(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := requiredCaptureGaps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) > 0 {
		var lines []string
		for _, gap := range gaps {
			lines = append(lines, fmt.Sprintf("%s job %s: %s の PASS 行が断言の log に入らない（%s）: %s",
				gap.workflow, gap.job, gap.name, gap.problem, strings.TrimSpace(gap.command)))
		}
		t.Errorf("required の PASS 行が、断言が読む log に届いていません:\n%s", strings.Join(lines, "\n"))
	}
}

// The check has to fail on the shape it was written for: a required test whose
// go test command is not verbose.
func TestCaptureDetectionFindsANonVerboseCommand(t *testing.T) {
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
	mustWrite("internal/alpha/alpha_test.go", "package alpha\n\nfunc TestAlphaThing(t *testing.T) {}\n")
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n"+
			"  alpha-job:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: |\n          set -euo pipefail\n"+
			"          log=\"$RUNNER_TEMP/go-test.log\"\n"+
			"          go test -count=1 ./internal/alpha | tee -a \"$log\"\n"+
			"          required=(\n            'TestAlphaThing'\n          )\n"+
			"          for name in \"${required[@]}\"; do\n"+
			"            grep -Eq -- \"^[[:space:]]*--- PASS: ${name} \\(\" \"$log\"\n"+
			"          done\n")

	gaps, err := requiredCaptureGaps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %v, want the non-verbose command", gaps)
	}
	if !strings.Contains(gaps[0].problem, "not -v") {
		t.Fatalf("problem = %q, want it to name the missing -v", gaps[0].problem)
	}

	// Making it verbose fixes the capture.
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n"+
			"  alpha-job:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: |\n          set -euo pipefail\n"+
			"          log=\"$RUNNER_TEMP/go-test.log\"\n"+
			"          go test -count=1 -v ./internal/alpha | tee -a \"$log\"\n"+
			"          required=(\n            'TestAlphaThing'\n          )\n"+
			"          for name in \"${required[@]}\"; do\n"+
			"            grep -Eq -- \"^[[:space:]]*--- PASS: ${name} \\(\" \"$log\"\n"+
			"          done\n")
	gaps, err = requiredCaptureGaps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a verbose tee'd command was still reported: %v", gaps)
	}
}

// A verbose command that writes to another log is not captured by the assertion.
func TestACaptureMustGoToTheAssertedLog(t *testing.T) {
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
	mustWrite("internal/alpha/alpha_test.go", "package alpha\n\nfunc TestAlphaThing(t *testing.T) {}\n")
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n"+
			"  alpha-job:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: |\n          set -euo pipefail\n"+
			"          log=\"$RUNNER_TEMP/go-test.log\"\n"+
			"          go test -count=1 -v ./internal/alpha | tee -a \"$RUNNER_TEMP/other.log\"\n"+
			"          required=(\n            'TestAlphaThing'\n          )\n"+
			"          for name in \"${required[@]}\"; do\n"+
			"            grep -Eq -- \"^[[:space:]]*--- PASS: ${name} \\(\" \"$log\"\n"+
			"          done\n")

	gaps, err := requiredCaptureGaps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %v, want the command writing the wrong log", gaps)
	}
	if !strings.Contains(gaps[0].problem, "asserted log") {
		t.Fatalf("problem = %q, want it to name the asserted log", gaps[0].problem)
	}
}
