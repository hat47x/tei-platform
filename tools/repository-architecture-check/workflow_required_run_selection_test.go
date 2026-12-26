package architecturecheck

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// This check pins one narrow claim about a workflow that names tests twice:
//
//   - a `go test -run '^A$|^B$…'` decides which tests run;
//   - a `required=( 'A' 'B' … )` list decides which tests must have PASSed.
//
// A name in `required` that no `-run` of the same workflow selects never runs, so
// the receipt check fails with "required test did not PASS" although nothing is
// broken. Measured on #6437: a new real-PostgreSQL test was added to `required`
// but not to the `-run` of that job (a parallel session had rewritten the
// regex), and the job failed with
// `required test did not PASS: TestACalendarDayIsAContractQueryInputOfARealPostgresRead`
// while the test itself had never been executed.
//
// The checks beside this one read the same two lists: every name must exist as a
// test function (#6289), and every DSN-gated test must be named by some workflow
// (#6301). Neither says that a `-run` in the workflow that requires the name
// selects it, which is the gap this closes.
//
// Only workflows whose every `go test` line is name-selective are judged. A
// workflow that also runs whole packages (no `-run` on some line) executes every
// test of those packages, so a required name there is not a dead one; those
// workflows are named in workflowRunsWholePackages with the reason.
//
// The comparison is the one `go test` makes: each `-run` argument is a Go
// regular expression matched against the test name, so `^TestPG` selects every
// name that starts with it and `^A$` selects exactly A. A required subtest name
// (`A/1001`) is checked by its function name, because `-run '^A$'` selects the
// parent and its subtests run with it.
func TestWorkflowRequiredNamesAreSelectedBySomeRun(t *testing.T) {
	root := filepath.Join("..", "..")

	var violations []string
	checked := 0
	for _, workflow := range readWorkflows(t, root) {
		if reason, allowed := workflowRunsWholePackages[workflow.name]; allowed {
			if !workflowHasAWholePackageRun(workflow.text) {
				violations = append(violations, fmt.Sprintf(
					"%s is listed as running whole packages (%s) but it runs only name-selective tests; remove the entry",
					workflow.name, reason))
			}
			continue
		}
		var expressions []*regexp.Regexp
		for _, m := range runRegexRe.FindAllStringSubmatch(workflow.text, -1) {
			expression, err := regexp.Compile(m[1])
			if err != nil {
				// A -run this check cannot compile is a workflow problem the
				// other checks report; skip it rather than fail here with a
				// message about the wrong thing.
				continue
			}
			expressions = append(expressions, expression)
		}
		for _, block := range requiredBlockRe.FindAllStringSubmatch(workflow.text, -1) {
			for _, m := range quotedNameRe.FindAllStringSubmatch(block[1], -1) {
				required := m[1]
				function := testFunctionName(required)
				checked++
				if !anyExpressionSelects(expressions, function) {
					violations = append(violations, fmt.Sprintf(
						"%s requires %q but none of its -run expressions selects %s, so the test never runs and the job fails with \"required test did not PASS\" although nothing is broken; name the test in the -run of the job that requires it",
						workflow.name, required, function))
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no required names found in a name-selective workflow; the check would pass without reading any")
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("%d required names are selected by no -run of their workflow:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// workflowRunsWholePackages names the workflows that run at least one package
// whole, so their required names may come from a run this check cannot see. An
// entry whose workflow no longer runs whole packages is reported as stale and
// must be removed, so the exemption cannot stay after the reason is gone.
var workflowRunsWholePackages = map[string]string{
	"tei-auth-security-postgres-ci.yml":   "runs `go test -race -count=3 -v ./internal/security/orgperson/postgres/ ./internal/security/consumerownrow/postgres/` and `go test -race -count=3 -v ./tools/reference-consumer-own-row-deployment/` with no -run, so every test of those packages runs and the required names below them are receipts of those whole-package runs",
	"tei-effect-fence-postgres-ci.yml":    "runs `go test -race -count=3 -v ./internal/security/effectcommit/... ./internal/security/legacyauthorization ./internal/execution` with no -run, so every test of those packages runs and the required names below it are receipts of that whole-package run",
	"tei-identity-link-postgres-ci.yml":   "runs `go test -race -count=3 -v ./internal/security/identitylink/...` with no -run, so every test of the identitylink packages runs and the required names below it are receipts of that whole-package run",
	"tei-person-link-postgres-ci.yml":     "runs `go test -race -count=3 -v ./internal/security/personlink/...` with no -run, so every test of the personlink packages runs and the required names below it are receipts of that whole-package run",
	"tei-reference-tools-postgres-ci.yml": "runs `go test -count=1 -p 1 -v` on four reference tool packages with no -run, so every test of those packages runs and the required names below it are receipts of that whole-package run",
}

// workflowHasAWholePackageRun reports whether some `go test` line names no
// -run, which runs its packages whole.
func workflowHasAWholePackageRun(text string) bool {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		at := strings.Index(trimmed, "go test ")
		if at < 0 {
			continue
		}
		// A workflow may put the packages and the -run on continuation lines
		// (a trailing backslash), so the statement is read to its end before
		// deciding: eight workflows write `go test -count=1 \` and `-run ...`
		// on the next line. Reading only the first line would call those whole-package
		// runs, and then the staleness check below could never fire for them.
		statement := trimmed[at:]
		for statementHasContinuation(statement) && i+1 < len(lines) {
			i++
			statement += " " + strings.TrimSpace(lines[i])
		}
		if strings.Contains(statement, "-run ") {
			continue
		}
		return true
	}
	return false
}

// statementHasContinuation reports whether a shell statement continues on the
// next line, which the workflow writes as a trailing backslash.
func statementHasContinuation(statement string) bool {
	return strings.HasSuffix(strings.TrimRight(statement, " \t"), "\\")
}

// anyExpressionSelects reports whether one of the expressions matches the test
// function name, which is how `go test -run` selects tests.
func anyExpressionSelects(expressions []*regexp.Regexp, function string) bool {
	for _, expression := range expressions {
		if expression.MatchString(function) {
			return true
		}
	}
	return false
}
