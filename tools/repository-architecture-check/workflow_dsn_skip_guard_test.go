package architecturecheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// This check pins the DSN-SKIP guard of the real-PostgreSQL workflow to the
// shape `go test -v` actually writes.
//
// The guard exists because a DSN-gated test that skips is green: the job passes
// while nothing reached the database. The guard therefore has to recognise a
// skip whose reason names a DSN. `go test -v` does not put the reason on the
// `--- SKIP:` line: it writes an indented `<file>.go:<line>: ...` line above it.
//
// Measured on 2026-12-16 against a real `go test -v` run:
//
//	=== RUN   TestBeta
//	    a_test.go:5: skip because TEI_VIEW_PG_DSN is not set
//	--- SKIP: TestBeta (0.00s)
//
// A pattern anchored on `--- SKIP:` alone cannot match that, so the guard was
// silent for every skip it was written to catch. This test fails if the guard
// returns to reading only the SKIP line.

const (
	pgSuitesWorkflow = ".github/workflows/tei-postgres-unrun-suites-ci.yml"

	// skipWithDSN is a verbatim shape of a DSN-gated skip in `go test -v` output.
	skipWithDSN = `=== RUN   TestDBCallBindsTypedDateInputOnRealPostgres
    db_call_typed_date_pg_test.go:22: TEI_VIEW_PG_DSN is unset; the db-call typed-date run was not run
--- SKIP: TestDBCallBindsTypedDateInputOnRealPostgres (0.00s)
PASS
ok  	tei/cmd/tei	0.412s
`

	// refusalNamingDSN is a refusal test that names a DSN without skipping.
	// The guard must not report this as a skip: it failed closed, as designed.
	refusalNamingDSN = `=== RUN   TestTheCLIRefusesAnUnsetDSN
    cli_db_callables_test.go:60: TEI_DB_CALL_PG_DSN must be set outside the Workspace
--- PASS: TestTheCLIRefusesAnUnsetDSN (0.00s)
PASS
ok  	tei/cmd/tei	0.204s
`

	// cleanRun has no skip at all.
	cleanRun = `=== RUN   TestAPlainTableCanBeCalledComplete
--- PASS: TestAPlainTableCanBeCalledComplete (0.00s)
PASS
ok  	tei/cmd/tei	0.331s
`
)

// posixToGoRegexp translates the POSIX character classes grep understands into
// the Go syntax, so the guard's pattern can be exercised without a shell.
func posixToGoRegexp(pattern string) string {
	replacer := strings.NewReplacer(
		"[[:space:]]", `\s`,
		"[[:digit:]]", `\d`,
		"[[:alnum:]]", `[\w]`,
	)
	return replacer.Replace(pattern)
}

// skippedWithDSN reports whether the guard finds a skip whose reason names a
// DSN. It mirrors the shell: read each `--- SKIP:` line together with the line
// directly above it.
func skippedWithDSN(log string, dsnReason *regexp.Regexp) bool {
	lines := strings.Split(log, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "--- SKIP:") {
			continue
		}
		reason := ""
		if i > 0 {
			reason = lines[i-1]
		}
		if dsnReason.MatchString(reason) {
			return true
		}
	}
	return false
}

// dsnReasonRe matches a skip reason that names a PostgreSQL DSN.
var dsnReasonRe = regexp.MustCompile(`(PG_DSN|PostgreSQL|tenant PostgreSQL)`)

// TestDSNSkipGuardReadsTheReasonLineOfASkip is the regression: the old shape
// (the whole pattern on the `--- SKIP:` line) misses a real skip, the paired
// shape catches it, and neither mistakes a refusal for a skip.
func TestDSNSkipGuardReadsTheReasonLineOfASkip(t *testing.T) {
	// The previous guard pattern, kept here as the negative control.
	oldPattern := posixToGoRegexp(`^[[:space:]]*--- SKIP: .*(PostgreSQL|PG_DSN|tenant PostgreSQL)`)
	oldRe := regexp.MustCompile(oldPattern)

	if oldRe.MatchString(skipWithDSN) {
		t.Fatalf("the old SKIP-line-only pattern now matches; this test's sample no longer shows the defect it guards against")
	}

	if !skippedWithDSN(skipWithDSN, dsnReasonRe) {
		t.Errorf("a DSN-gated skip was not detected: the guard would report a green job while nothing reached PostgreSQL\nlog:\n%s", skipWithDSN)
	}

	if skippedWithDSN(refusalNamingDSN, dsnReasonRe) {
		t.Errorf("a refusal that names a DSN was reported as a skip: the guard must only read the reason of a SKIP")
	}

	if skippedWithDSN(cleanRun, dsnReasonRe) {
		t.Errorf("a run without a skip was reported as a skip")
	}
}

// TestTheDSNSkipGuardPairsTheReasonWithASkip pins the workflow itself: the
// guard must read the line above a SKIP, not the SKIP line alone.
func TestTheDSNSkipGuardPairsTheReasonWithASkip(t *testing.T) {
	path := filepath.Join("..", "..", filepath.FromSlash(pgSuitesWorkflow))
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(text), "\n")

	var guard []string
	for i, line := range lines {
		if !strings.Contains(line, "--- SKIP:") || !strings.Contains(line, "grep") {
			continue
		}
		// Collect the whole if-statement: the pipeline continues on the next line.
		chunk := []string{line}
		for j := i + 1; j < len(lines) && j <= i+2; j++ {
			next := lines[j]
			if strings.HasSuffix(strings.TrimSpace(lines[j-1]), `\`) ||
				strings.HasPrefix(strings.TrimSpace(next), "|") {
				chunk = append(chunk, next)
				continue
			}
			break
		}
		// Other guards name one test and fail when it skips; they need no reason
		// line. This check is about the guard that recognises a DSN in the reason.
		if strings.Contains(strings.Join(chunk, "\n"), "PG_DSN") ||
			strings.Contains(strings.Join(chunk, "\n"), "PostgreSQL") {
			guard = chunk
			break
		}
	}

	if guard == nil {
		t.Fatalf("%s no longer states a DSN-SKIP guard", pgSuitesWorkflow)
	}

	joined := strings.Join(guard, "\n")
	if !strings.Contains(joined, "-B1") {
		t.Errorf("the DSN-SKIP guard does not read the line before a SKIP, so it cannot see the reason `go test -v` writes there:\n%s", joined)
	}
	// `--` ends option parsing, so an option written after it is read as a file
	// name: `grep -E -- PATTERN -B1 "$log"` fails with "-B1: No such file or
	// directory" and the guard reports nothing. Measured in git-bash on
	// 2026-12-16. The option has to precede the separator.
	if sep := strings.Index(joined, "-- "); sep >= 0 && strings.Contains(joined[sep:], "-B1") {
		t.Errorf("the DSN-SKIP guard writes -B1 after the `--` separator, so grep reads it as a file name:\n%s", joined)
	}
	if !strings.Contains(joined, "PG_DSN") {
		t.Errorf("the DSN-SKIP guard no longer looks for a DSN in the reason:\n%s", joined)
	}
	if strings.Contains(joined, `--- SKIP: .*(`) {
		t.Errorf("the DSN-SKIP guard is anchored on the SKIP line again, which never carries the reason:\n%s", joined)
	}
}
