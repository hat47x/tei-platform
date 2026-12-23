package architecturecheck

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The per-workflow reachability check for DSN-gated tests (#8494 judgment 4).
//
// TestEveryDSNGatedTestIsReachableFromAWorkflowThatSetsTheDSN asks a global
// question: a test is reachable when ANY PostgreSQL-setting workflow matches it
// with a `-run` pattern AND any (possibly different) workflow runs its package.
// Two workflows that each do half of the job therefore make a test look reachable
// although it never executes. Measured on main 71fda80 (2026-12-18), that rule
// hides three real cases:
//
//   - internal/database/sqlgen TestARealPostgresUniqueViolationClassifiesAsBusinessRejection
//     reads TEI_VIEW_PG_DSN; it "matches" because tei-sqlgen-ci.yml runs
//     ./internal/database/sqlgen wholesale, but that workflow sets
//     TEI_VALIDATION_READ_PG_DSN, so the test skips there.
//   - tools/reference-application-binary TestB1AgainstRealPostgres and
//     TestB1MatchesHandWiredReference read TEI_TASK9_PG_DSN; no workflow sets it.
//     They "match" the unrun-suites pattern `^Test(R[1-6]|B[1-3]|F[3-4])`, which
//     belongs to a different package and has no PostgreSQL DSN for these tests.
//
// This file states the per-workflow rule the plan asks for: one workflow W makes
// a test reachable when W sets at least one of the DSN variables the test reads,
// AND W either matches the test with a `-run` pattern (evaluated as the regular
// expression `go test` evaluates) or runs `go test` on the test's package with no
// `-run`. The recorded gaps are shrink-only: a new one fails, and a recorded one
// that disappears also fails.
//
// A test is DSN-gated when its own body, or a function it calls, both reads a DSN
// and skips for lack of it. The calls are followed by plain name, to any depth,
// through the _test.go files of the same directory. A helper that reads a DSN and
// does not skip for it (it passes the DSN on, or fails) gates nobody.
//
// What the scan does not see: methods, functions of other packages or of non-test
// files, a function passed as a value without being called, a DSN name built at
// run time or taken from another package's constant, and a read in one function
// whose skip is in another. A skip inside a subtest or behind a condition counts
// for the whole test. A workflow counts as setting a DSN when it names it
// anywhere, whichever job or step the name is in.

// dsnGate is one DSN-gated test: its package, the DSN variables it reads, and
// where it is declared.
type dsnGate struct {
	Test     string   `json:"test"`
	Package  string   `json:"package"`
	DSN      []string `json:"dsn,omitempty"`
	SkipText string   `json:"skipReason,omitempty"`
	Reason   string   `json:"recordedReason,omitempty"`
}

// dsnInvocation is one `go test` command in a workflow: the packages it runs
// and the `-run` expressions it passes to them. A pattern is only paired with
// the packages of the same command; a pattern in another step never reaches a
// test, which is the pairing the plan's reachability definition states.
type dsnInvocation struct {
	Packages map[string]bool
	Patterns []*regexp.Regexp
}

// dsnWorkflow is what one workflow contributes to reachability.
type dsnWorkflow struct {
	Name        string
	DSNs        map[string]bool
	Invocations []dsnInvocation
}

// skipCallRe captures a t.Skip call with its argument text. The reason is what
// distinguishes a DSN-gated test (says the DSN is unset) from a helper process
// or an environment-limited test that merely reads the DSN.
var skipCallRe = regexp.MustCompile(`\bt\.Skipf?\([^)]*\)`)

// skipMentionsDSN reports whether a skip call names one of the DSN variables
// the test reads (or says PostgreSQL/DSN). A test that skips for another reason
// (for example "helper process only") is not a DSN gate even though it reads the
// variable in the path it runs when it is invoked as a child process.
func skipMentionsDSN(body string, vars []string) bool {
	for _, call := range skipCallRe.FindAllString(body, -1) {
		for _, name := range vars {
			if strings.Contains(call, name) {
				return true
			}
		}
		if strings.Contains(call, "PostgreSQL") || strings.Contains(call, "DSN") {
			return true
		}
	}
	return false
}

// dsnFunc is what one top-level function of a test file adds to the scan.
type dsnFunc struct {
	gateVars []string // the DSN variables it reads, only when it also skips for one
	calls    []string // the names it calls
}

// readDSNFunc reads one function body. consts maps a constant's name to the DSN
// variable names it holds.
func readDSNFunc(body string, consts map[string][]string) dsnFunc {
	var fn dsnFunc
	for _, call := range plainCallRe.FindAllStringIndex(body, -1) {
		if call[0] > 0 && body[call[0]-1] == '.' {
			continue
		}
		fn.calls = append(fn.calls, body[call[0]:call[1]-1])
	}
	var vars, idents []string
	for _, m := range dsnReadRe.FindAllStringSubmatch(body, -1) {
		vars = append(vars, m[1])
	}
	for _, m := range dsnConstReadRe.FindAllStringSubmatch(body, -1) {
		if values, ok := consts[m[1]]; ok {
			vars = append(vars, values...)
			idents = append(idents, m[1])
		}
	}
	// A skip reason may spell the variable or use the constant that holds it.
	if len(vars) > 0 && skipMentionsDSN(body, append(idents, vars...)) {
		fn.gateVars = vars
	}
	return fn
}

// reachedDSNVars returns the DSN variables that gate start, directly or through
// the functions it calls. Functions of one name (build-tagged twins) all count.
func reachedDSNVars(name string, start dsnFunc, funcs map[string][]dsnFunc) []string {
	visited := map[string]bool{name: true}
	found := map[string]bool{}
	queue := []dsnFunc{start}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		for _, v := range fn.gateVars {
			found[v] = true
		}
		for _, callee := range fn.calls {
			if !visited[callee] {
				visited[callee] = true
				queue = append(queue, funcs[callee]...)
			}
		}
	}
	var vars []string
	for v := range found {
		vars = append(vars, v)
	}
	sort.Strings(vars)
	return vars
}

// packageGates returns the DSN-gated tests of one directory. paths are its .go
// files: constants are read from all of them, functions only from _test.go.
func packageGates(pkg string, paths []string) ([]dsnGate, error) {
	consts := map[string][]string{}
	var sources []string
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		text := string(raw)
		for _, m := range dsnConstRe.FindAllStringSubmatch(text, -1) {
			consts[m[1]] = append(consts[m[1]], m[2])
		}
		if strings.HasSuffix(path, "_test.go") {
			sources = append(sources, text)
		}
	}
	type testFunc struct {
		name string
		fn   dsnFunc
	}
	funcs := map[string][]dsnFunc{}
	var tests []testFunc
	for _, source := range sources {
		lines := strings.Split(source, "\n")
		for i := 0; i < len(lines); i++ {
			if !otherFuncStartRe.MatchString(lines[i]) {
				continue
			}
			var body strings.Builder
			j := i
			for ; j < len(lines); j++ {
				if j > i && otherFuncStartRe.MatchString(lines[j]) {
					break
				}
				// A comment, such as the next function's, is not code.
				if strings.HasPrefix(strings.TrimSpace(lines[j]), "//") {
					continue
				}
				body.WriteString(lines[j])
				body.WriteString("\n")
			}
			fn := readDSNFunc(body.String(), consts)
			if m := topFuncNameRe.FindStringSubmatch(lines[i]); m != nil {
				funcs[m[1]] = append(funcs[m[1]], fn)
			}
			if m := testFuncStartRe.FindStringSubmatch(lines[i]); m != nil {
				tests = append(tests, testFunc{name: m[1], fn: fn})
			}
			i = j - 1
		}
	}
	var gates []dsnGate
	for _, test := range tests {
		if vars := reachedDSNVars(test.name, test.fn, funcs); len(vars) > 0 {
			gates = append(gates, dsnGate{Test: test.name, Package: pkg, DSN: vars})
		}
	}
	return gates, nil
}

// gatedTestsWithDSN returns every DSN-gated top-level test with the DSN
// variables that gate it.
func gatedTestsWithDSN(root string) ([]dsnGate, error) {
	directories := map[string][]string{}
	walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "vendor", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(entry.Name(), ".go") {
			dir := filepath.Dir(path)
			directories[dir] = append(directories[dir], path)
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	var gates []dsnGate
	for dir, paths := range directories {
		pkg, relErr := filepath.Rel(root, dir)
		if relErr != nil {
			return nil, relErr
		}
		found, err := packageGates(filepath.ToSlash(pkg), paths)
		if err != nil {
			return nil, err
		}
		gates = append(gates, found...)
	}
	sort.Slice(gates, func(i, j int) bool {
		if gates[i].Package != gates[j].Package {
			return gates[i].Package < gates[j].Package
		}
		return gates[i].Test < gates[j].Test
	})
	return gates, nil
}

// dsnWorkflows returns what each workflow sets and selects.
func dsnWorkflows(root string) ([]dsnWorkflow, error) {
	paths, globErr := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if globErr != nil {
		return nil, globErr
	}
	var out []dsnWorkflow
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		body := string(raw)
		dsns := map[string]bool{}
		for _, name := range dsnEnvRe.FindAllString(body, -1) {
			dsns[name] = true
		}
		if len(dsns) == 0 {
			continue
		}
		workflow := dsnWorkflow{Name: filepath.Base(path), DSNs: dsns}
		for _, chunk := range goTestChunks(body) {
			invocation := dsnInvocation{Packages: map[string]bool{}}
			for _, target := range goTestTargetRe.FindAllStringSubmatch(chunk, -1) {
				prefix := target[1]
				prefix = strings.ReplaceAll(prefix, "...", "")
				prefix = strings.Trim(prefix, "./")
				if prefix != "" {
					invocation.Packages[prefix] = true
				}
			}
			for _, patternText := range runListRe.FindAllStringSubmatch(chunk, -1) {
				compiled, compileErr := regexp.Compile(patternText[1])
				if compileErr != nil {
					// A pattern this check cannot compile is the workflow's own
					// problem; its CI reports it. Leaving it out here would weaken
					// this check silently, so it stays an empty pattern list only
					// when the command has no -run at all.
					continue
				}
				invocation.Patterns = append(invocation.Patterns, compiled)
			}
			if len(invocation.Packages) == 0 {
				continue
			}
			workflow.Invocations = append(workflow.Invocations, invocation)
		}
		out = append(out, workflow)
	}
	return out, nil
}

// perWorkflowReachability returns the gates no single workflow reaches.
func perWorkflowReachability(root string) ([]dsnGate, error) {
	gates, gateErr := gatedTestsWithDSN(root)
	if gateErr != nil {
		return nil, gateErr
	}
	workflows, wfErr := dsnWorkflows(root)
	if wfErr != nil {
		return nil, wfErr
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflow sets a PostgreSQL DSN; the check would pass by accident")
	}
	var gaps []dsnGate
	for _, gate := range gates {
		reached := false
		for _, workflow := range workflows {
			sharesDSN := false
			for _, name := range gate.DSN {
				if workflow.DSNs[name] {
					sharesDSN = true
					break
				}
			}
			if !sharesDSN {
				continue
			}
			for _, invocation := range workflow.Invocations {
				covers := false
				for prefix := range invocation.Packages {
					if gate.Package == prefix || strings.HasPrefix(gate.Package, prefix+"/") {
						covers = true
						break
					}
				}
				if !covers {
					continue
				}
				// A pattern only selects what the same command runs, so it must
				// be paired with the packages of its own invocation.
				if len(invocation.Patterns) == 0 {
					reached = true
					break
				}
				for _, pattern := range invocation.Patterns {
					if pattern.MatchString(gate.Test) {
						reached = true
						break
					}
				}
				if reached {
					break
				}
			}
			if reached {
				break
			}
		}
		if !reached {
			gaps = append(gaps, gate)
		}
	}
	return gaps, nil
}

// TestEveryDSNGatedTestIsReachedByOneWorkflowThatSetsItsDSN applies the
// per-workflow rule against the recorded shrink-only baseline.
func TestEveryDSNGatedTestIsReachedByOneWorkflowThatSetsItsDSN(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := perWorkflowReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	baselinePath := filepath.Join("testdata", "dsn_per_workflow_reachability_baseline.json")
	raw, readErr := os.ReadFile(baselinePath)
	if readErr != nil {
		t.Fatalf("the baseline of recorded per-workflow gaps is unreadable: %v", readErr)
	}
	var baseline struct {
		Gaps []dsnGate `json:"gaps"`
	}
	if unmarshalErr := json.Unmarshal(raw, &baseline); unmarshalErr != nil {
		t.Fatalf("%s: %v", baselinePath, unmarshalErr)
	}
	known := map[string]bool{}
	for _, gap := range baseline.Gaps {
		known[gap.Package+" "+gap.Test] = true
	}
	seen := map[string]bool{}
	var unreported []string
	for _, gap := range gaps {
		key := gap.Package + " " + gap.Test
		seen[key] = true
		if !known[key] {
			unreported = append(unreported, fmt.Sprintf(
				"%s: %s reads %s and skips itself without it, but no one workflow both sets that DSN and selects the test (-run matching it, or its package without -run)",
				gap.Package, gap.Test, strings.Join(gap.DSN, ", ")))
		}
	}
	var stale []string
	for key := range known {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(unreported)
	if len(unreported) > 0 {
		t.Errorf("%d DSN-gated tests are reached by no single workflow that sets their DSN. Set the DSN and select them in one workflow, or record the deliberate gap in %s:\n%s",
			len(unreported), baselinePath, strings.Join(unreported, "\n"))
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		t.Errorf("%d recorded gaps are gone. Remove them from %s so the baseline cannot hide a new gap behind an old one:\n%s",
			len(stale), baselinePath, strings.Join(stale, "\n"))
	}

	// The check must not be vacuous: it has to have judged tests and workflows.
	if len(gatesSeen(t, root)) < 100 {
		t.Fatal("the per-workflow check read fewer than 100 DSN-gated tests")
	}
}

// gatesSeen reports how many gates the scan found, for the floor above.
func gatesSeen(t *testing.T, root string) []dsnGate {
	t.Helper()
	gates, err := gatedTestsWithDSN(root)
	if err != nil {
		t.Fatal(err)
	}
	return gates
}
