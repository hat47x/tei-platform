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

// The two lists inside a workflow are not enough on their own.
//
//   - `required=( 'A' 'B' … )` says which tests must have PASSed.
//   - `go test <packages> -run '^A$|^B$…'` says which tests run.
//
// The check beside this one (workflow_required_run_selection_test.go) compares
// the two and reports a required name that no `-run` of the workflow selects.
// It reads the workflow as one text, so a `-run` in any job counts for a name
// in any other job: the comparison is by name, not by package.
//
// A `-run` selects a test only if the `go test` it belongs to also names the
// package that declares that test. Two lines can agree on the name and still
// run different packages:
//
//	go test ./internal/graphview/ -run '^TestTheRendererKeeps…$'
//	go test ./cmd/tei/            -run '^…|^TestEveryDeclaredLossCodeIsReachableByConstruction$|…'
//
// Measured on #8723 (2026-12-13): a new test was added to `internal/graphview`
// and to `required`, and its name was appended to the `cmd/tei` line's `-run`.
// The name was selected, the package that declares it was not run, so the test
// never executed and the job failed with
// `required test did not PASS: TestEveryDeclaredLossCodeIsReachableByConstruction`.
// The name-only check stayed green because the name did appear in a `-run`.
//
// This check closes that gap: for every required name, at least one `go test`
// invocation must both select the name and run the package that declares the
// test function.
//
// A workflow that runs at least one package whole is exempt for the same reason
// and under the same list as the name-only check (workflowRunsWholePackages):
// such a run executes every test of its packages, so a required name is not
// dead there, and the exemption is reported stale when the whole-package run
// disappears.

// goTestStatementRe captures a `go test` argument block: packages and flags up
// to the end of the shell statement.
var goTestStatementRe = regexp.MustCompile(`go test ([^|&;\n]*)`)

// invocationPackageRe captures a package argument that names this repository's
// own packages (`./…` from the module root).
var invocationPackageRe = regexp.MustCompile(`\.\/[^\s]+`)

// invocationRunRe captures the argument of a `-run` flag inside one statement.
var invocationRunRe = regexp.MustCompile(`-run '([^']*)'`)

func TestWorkflowRequiredNamesRunInThePackageThatDeclaresThem(t *testing.T) {
	root := filepath.Join("..", "..")
	byDir := testNamesByDir(t, root)

	var violations []string
	checked := 0
	for _, workflow := range readWorkflows(t, root) {
		if _, allowed := workflowRunsWholePackages[workflow.name]; allowed {
			continue
		}
		invocations := workflowGoTestInvocations(workflow.text)
		for _, block := range requiredBlockRe.FindAllStringSubmatch(workflow.text, -1) {
			for _, m := range quotedNameRe.FindAllStringSubmatch(block[1], -1) {
				required := m[1]
				function := testFunctionName(required)
				declaringDirs := dirsDeclaringTest(byDir, function)
				if len(declaringDirs) == 0 {
					// A name no package declares is reported by
					// TestWorkflowRequiredNamesAreTestFunctions.
					continue
				}
				checked++
				if anyInvocationRunsTheDeclaringPackage(invocations, declaringDirs, function) {
					continue
				}
				violations = append(violations, fmt.Sprintf(
					"%s requires %q but no `go test` invocation both selects %s and runs the package that declares it (%s); the name is selected on a line that runs another package, so the test never executes and the job fails with \"required test did not PASS\" although the test exists",
					workflow.name, required, function, strings.Join(declaringDirs, ", ")))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no required names in a workflow whose tests are name-selective; the check would pass without reading any")
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		t.Fatalf("%d required names are selected by a `-run` that runs another package:\n%s",
			len(violations), strings.Join(violations, "\n"))
	}
}

// goTestInvocation is one `go test` statement: the packages it runs and the
// selection expressions it passes, if any.
type goTestInvocation struct {
	packages []string
	run      []*regexp.Regexp
}

// workflowGoTestInvocations reads every `go test` statement of a workflow,
// joining the continuation lines a workflow uses to wrap long arguments.
func workflowGoTestInvocations(text string) []goTestInvocation {
	lines := strings.Split(text, "\n")
	var out []goTestInvocation
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		at := strings.Index(trimmed, "go test ")
		if at < 0 {
			continue
		}
		statement := trimmed[at:]
		for statementHasContinuation(statement) && i+1 < len(lines) {
			i++
			statement += " " + strings.TrimSpace(lines[i])
		}
		out = append(out, parseGoTestStatement(statement))
	}
	return out
}

// parseGoTestStatement splits one `go test` statement into the packages it
// names and the `-run` expressions it passes.
func parseGoTestStatement(statement string) goTestInvocation {
	var invocation goTestInvocation
	for _, match := range invocationRunRe.FindAllStringSubmatch(statement, -1) {
		expression, err := regexp.Compile(match[1])
		if err != nil {
			// A -run this check cannot compile is reported by the other
			// checks; leaving it out here keeps the failure message about
			// the right thing.
			continue
		}
		invocation.run = append(invocation.run, expression)
	}
	for _, match := range invocationPackageRe.FindAllString(statement, -1) {
		invocation.packages = append(invocation.packages, strings.Trim(match, `"'`))
	}
	return invocation
}

// dirsDeclaringTest returns every directory (workflow-facing `./dir`) that
// declares the test function.
func dirsDeclaringTest(byDir map[string]map[string]bool, function string) []string {
	var dirs []string
	for dir, names := range byDir {
		if names[function] {
			dirs = append(dirs, "./"+filepath.ToSlash(dir))
		}
	}
	sort.Strings(dirs)
	return dirs
}

// anyInvocationRunsTheDeclaringPackage reports whether one `go test`
// invocation both selects the function and runs a package that declares it.
// An invocation without `-run` runs every test of its packages; `./...` runs
// every package; `./a/...` runs every package under `a`.
func anyInvocationRunsTheDeclaringPackage(invocations []goTestInvocation, declaringDirs []string, function string) bool {
	for _, invocation := range invocations {
		if !invocationCoversAnyDir(invocation.packages, declaringDirs) {
			continue
		}
		if len(invocation.run) == 0 {
			return true
		}
		if anyExpressionSelects(invocation.run, function) {
			return true
		}
	}
	return false
}

// invocationCoversAnyDir reports whether the packages of one invocation
// include one of the directories that declare the test.
func invocationCoversAnyDir(packages, declaringDirs []string) bool {
	for _, pkg := range packages {
		pkg = strings.TrimSuffix(pkg, "/")
		switch {
		case pkg == "./..." || pkg == ".":
			return true
		case strings.HasSuffix(pkg, "/..."):
			prefix := strings.TrimSuffix(pkg, "...")
			for _, dir := range declaringDirs {
				if strings.HasPrefix(dir+"/", prefix) {
					return true
				}
			}
		default:
			for _, dir := range declaringDirs {
				if pkg == dir {
					return true
				}
			}
		}
	}
	return false
}

// TestWorkflowInvocationParsingIsNotEmpty proves the parser above reads real
// workflows: a parser that returned nothing would make every required name pass
// this check by accident.
func TestWorkflowInvocationParsingIsNotEmpty(t *testing.T) {
	root := filepath.Join("..", "..")
	workflows := readWorkflows(t, root)
	statements, withRun, withPackages := 0, 0, 0
	for _, workflow := range workflows {
		for _, invocation := range workflowGoTestInvocations(workflow.text) {
			statements++
			if len(invocation.run) > 0 {
				withRun++
			}
			if len(invocation.packages) > 0 {
				withPackages++
			}
			// A `go test -run '…'` with no package argument runs the package
			// of the working directory the step changed into, which this
			// check cannot resolve to a directory; such a statement simply
			// covers no declaring package here.
		}
	}
	if statements == 0 || withRun == 0 || withPackages == 0 {
		t.Fatalf("read %d `go test` statements (%d with -run, %d naming a ./ package); the parser found nothing, so the check above would pass by accident",
			statements, withRun, withPackages)
	}
	if _, err := os.Stat(filepath.Join(root, ".github", "workflows")); err != nil {
		t.Fatal(err)
	}
}
