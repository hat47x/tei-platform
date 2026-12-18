package architecturecheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// A real-PostgreSQL step that skips a DSN-gated test exits 0, so the job would
// stay green while nothing reached the database. `go test -v` does not write the
// reason on the `--- SKIP:` summary line: it writes an indented
// `<file>.go:<line>: ...` diagnostic line above it. A grep pattern that puts a
// DSN name on the `--- SKIP:` line therefore never matches a real reason; it
// can only match when a test is named after the variable, which is accidental.
//
// The workflows used to carry that dead pattern in 16 places. This check
// forbids the shape and pins the shared guard that reads the diagnostic line,
// so a new workflow cannot copy the old grep and look guarded while it is not.

const realPostgresSkipGuard = "tools/check-real-postgres-skip.sh"

// deadSkipGuardAllowed names the workflow that still carries the dead pattern
// because its replacement is reviewed separately (#9067). The exemption is only
// meaningful while the dead pattern is there: once the workflow either loses the
// pattern or adopts the inline paired-reason form (a previous-line awk), the
// reason for the exemption is gone and the entry should be deleted. Either
// replacement is accepted here so that merging #9067 before this PR (or after
// it) cannot fail the check for the wrong reason.
var deadSkipGuardAllowed = map[string]string{
	"tei-postgres-unrun-suites-ci.yml": "the guard is being replaced by the open #9067; remove this entry once that lands",
}

// pairedReasonGuard reports whether a workflow already reads the diagnostic line
// above a SKIP with awk's `previous` variable instead of matching the summary
// line. #9067 introduced this form, so it is treated as a valid replacement.
func pairedReasonGuard(text string) bool {
	return strings.Contains(text, "previous") && strings.Contains(text, "--- SKIP:")
}

// TestNoWorkflowMatchesADSNOnTheSkipSummaryLine forbids the dead guard shape.
func TestNoWorkflowMatchesADSNOnTheSkipSummaryLine(t *testing.T) {
	root := filepath.Join("..", "..")
	workflows := readWorkflows(t, root)
	if len(workflows) == 0 {
		t.Fatal("no workflows read; the check would pass without inspecting any")
	}

	guarded := 0
	paired := map[string]bool{}
	violationsByWorkflow := map[string][]string{}
	for _, workflow := range workflows {
		if strings.Contains(workflow.text, realPostgresSkipGuard) {
			guarded++
		}
		paired[workflow.name] = pairedReasonGuard(workflow.text)
		for i, line := range strings.Split(workflow.text, "\n") {
			if !strings.Contains(line, "grep") {
				continue
			}
			// Any grep whose pattern pairs the SKIP summary line with a DSN
			// variable can only match a test name, never the reason.
			if strings.Contains(line, "--- SKIP:") && strings.Contains(line, "PG_DSN") {
				violationsByWorkflow[workflow.name] = append(
					violationsByWorkflow[workflow.name],
					workflow.name+":"+itoa(i+1)+": "+strings.TrimSpace(line))
			}
		}
	}

	var violations []string
	for name, lines := range violationsByWorkflow {
		// The exemption covers the transition before a paired-reason guard
		// exists. Once the workflow has one, a dead pattern alongside it is not
		// transitional any more, so it is reported like anywhere else.
		if _, allowed := deadSkipGuardAllowed[name]; allowed && !paired[name] {
			continue
		}
		violations = append(violations, lines...)
	}
	var stale []string
	for name, reason := range deadSkipGuardAllowed {
		if len(violationsByWorkflow[name]) == 0 && !paired[name] {
			stale = append(stale, name+": "+reason)
		}
	}
	if guarded < 8 {
		t.Fatalf("only %d workflows call %s; the shared guard is not used across the real-PostgreSQL jobs", guarded, realPostgresSkipGuard)
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("%d workflow guards match a DSN name on the SKIP summary line, where go test -v never writes the reason; call %s instead:\n%s",
			len(violations), realPostgresSkipGuard, strings.Join(violations, "\n"))
	}
	if len(stale) > 0 {
		t.Fatalf("deadSkipGuardAllowed entries are stale because their workflow no longer carries the pattern; remove them:\n%s",
			strings.Join(stale, "\n"))
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := make([]byte, 0, 8)
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// TestEveryRealPostgresWorkflowProtectsAgainstASilentSkip is the floor for a
// new real-PostgreSQL job: setting a DSN and running `go test` is not enough.
// The job must either call the shared guard, grep the log for SKIP (negatively
// or with the paired reason form), demand named PASS receipts, or assert per
// case that the database-backed cases passed. A workflow with none of these can
// go green with an empty database, which is the failure this check exists for.
func TestEveryRealPostgresWorkflowProtectsAgainstASilentSkip(t *testing.T) {
	dnsWorkflows := 0
	var unprotected []string
	for _, workflow := range readWorkflows(t, filepath.Join("..", "..")) {
		text := workflow.text
		if !regexp.MustCompile(`(?m)^\s+TEI[A-Za-z0-9_]*_PG_DSN:|^\s+POSTGRES_DSN:`).MatchString(text) {
			continue
		}
		if !strings.Contains(text, "go test") {
			continue
		}
		dnsWorkflows++
		protected := strings.Contains(text, realPostgresSkipGuard) ||
			regexp.MustCompile(`grep[^\n]*SKIP`).MatchString(text) ||
			strings.Contains(text, "required=(") ||
			strings.Contains(text, "'pass'")
		if !protected {
			unprotected = append(unprotected, workflow.name)
		}
	}
	if dnsWorkflows < 8 {
		t.Fatalf("read only %d real-PostgreSQL workflows; the check would pass on an empty scan", dnsWorkflows)
	}
	if len(unprotected) > 0 {
		t.Fatalf("real-PostgreSQL workflows can go green with a skipped database test; add the shared guard or a named/state receipt: %s",
			strings.Join(unprotected, ", "))
	}
}

// findBash locates a bash that can run the guard script.
func findBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "windows" {
		if path, err := exec.LookPath("bash"); err == nil {
			return path
		}
		t.Skip("bash is not installed")
	}
	path := filepath.Join(os.Getenv("ProgramFiles"), "Git", "bin", "bash.exe")
	if _, err := os.Stat(path); err != nil {
		t.Skip("Git Bash is not installed at the default Windows location")
	}
	return path
}

func posixPath(path string) string {
	slashed := filepath.ToSlash(path)
	if runtime.GOOS == "windows" && len(slashed) > 2 && slashed[1] == ':' {
		return "/" + strings.ToLower(slashed[:1]) + slashed[2:]
	}
	return slashed
}

// TestRealPostgresSkipGuardScriptBehaviour executes the shared guard itself.
func TestRealPostgresSkipGuardScriptBehaviour(t *testing.T) {
	bash := findBash(t)
	script, err := filepath.Abs(filepath.Join("..", "..", "tools", "check-real-postgres-skip.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("the shared guard is missing: %v", err)
	}

	cases := []struct {
		name     string
		log      string
		wantErr  bool
		evidence string
	}{
		{
			name: "dsn reason above a skip",
			log: "=== RUN   TestRead\n" +
				"    read_test.go:9: TEI_VIEW_PG_DSN is unset\n" +
				"--- SKIP: TestRead (0.00s)\nPASS\n",
			wantErr:  true,
			evidence: "TEI_VIEW_PG_DSN is unset",
		},
		{
			name: "indented subtest skip",
			log: "=== RUN   TestRead/child\n" +
				"    read_test.go:9: TEI_TEST_POSTGRES_DSN is unset\n" +
				"    --- SKIP: TestRead/child (0.00s)\n",
			wantErr:  true,
			evidence: "TEI_TEST_POSTGRES_DSN is unset",
		},
		{
			name: "unrelated skip with PostgreSQL in the test name",
			log: "=== RUN   TestReadOnPostgreSQL\n" +
				"    read_test.go:9: short mode\n" +
				"--- SKIP: TestReadOnPostgreSQL (0.00s)\n",
		},
		{
			name: "refusal names a DSN but does not skip",
			log: "=== RUN   TestRefusal\n" +
				"    cli_test.go:9: TEI_VIEW_PG_DSN must be set\n" +
				"--- PASS: TestRefusal (0.00s)\nPASS\n",
		},
		{
			name: "clean run",
			log:  "--- PASS: TestRead (0.00s)\nPASS\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logPath := filepath.Join(dir, "go-test.log")
			if err := os.WriteFile(logPath, []byte(tc.log), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bash, "-c", `bash "`+posixPath(script)+`" "`+posixPath(logPath)+`"`)
			out, err := cmd.CombinedOutput()
			if tc.wantErr {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("expected exit 1 with evidence, got err=%v out=%s", err, out)
				}
				if !strings.Contains(string(out), tc.evidence) {
					t.Fatalf("the guard did not print the reason line: %s", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected rejection: %v\n%s", err, out)
			}
		})
	}

	t.Run("missing log is refused", func(t *testing.T) {
		dir := t.TempDir()
		cmd := exec.Command(bash, "-c", `bash "`+posixPath(script)+`" "`+posixPath(filepath.Join(dir, "absent.log"))+`"`)
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 {
			t.Fatalf("expected exit 2 for an unreadable log, got err=%v out=%s", err, out)
		}
		if !strings.Contains(string(out), "unreadable") {
			t.Fatalf("missing-log message not printed: %s", out)
		}
	})
}
