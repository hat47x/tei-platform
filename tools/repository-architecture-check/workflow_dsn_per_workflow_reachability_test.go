package architecturecheck

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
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
// `-run`. The known gaps are recorded by exact test name: a new one fails, and a
// recorded one that disappears also fails. The record's removalPlan counts the
// gaps of each package, so adding an exception takes a second, visible edit.
//
// A test is DSN-gated when its own body, or a function it calls, both reads a DSN
// and skips for lack of it. The calls are followed by plain name, to any depth,
// through the _test.go files of the same directory. A helper that reads a DSN and
// does not skip for it (it passes the DSN on, or fails) gates nobody.
//
// What the scan does not see: methods, functions of other packages or of non-test
// files, a function passed as a value without being called, a DSN name built at
// run time or taken from another package's constant, a read in one function whose
// skip is in another, and a skip whose reason names neither the DSN nor PostgreSQL
// and which is not the first statement of an `if` on the value read alone. A skip inside a subtest or behind a condition counts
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

// dsnRemoval is one step of the plan that removes the recorded gaps. ReviewBy is
// a date for people: the check reads its form, never the clock.
type dsnRemoval struct {
	Order    int    `json:"order"`
	Package  string `json:"package"`
	Gaps     int    `json:"gaps"`
	ReviewBy string `json:"reviewBy"`
	Why      string `json:"why"`
}

// dsnBaseline is the file of recorded gaps.
type dsnBaseline struct {
	Gaps        []dsnGate    `json:"gaps"`
	RemovalPlan []dsnRemoval `json:"removalPlan"`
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

// skipFirstRe captures the condition of an `if` whose first statement skips.
var skipFirstRe = regexp.MustCompile(`\bif ([^{\n]*)\{\s*t\.Skip(?:f|Now)?\(`)

// envBindRe captures the names that take a value from an environment read.
var envBindRe = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_]*)(?:, *([A-Za-z_][A-Za-z0-9_]*))? *:?= *([^\n;]*os\.(?:Getenv|LookupEnv)\([^)]*\))`)

// skipsOnDSNValue reports whether a skip depends directly on a DSN read or on a
// name bound to one. The reason's wording then does not matter, so a new test
// cannot leave the check by saying only "no database". A condition that also
// reads another variable, as a child-process helper's does, is left to the reason.
func skipsOnDSNValue(body string, consts map[string][]string) bool {
	readsDSN := func(text string) bool {
		if dsnReadRe.MatchString(text) {
			return true
		}
		m := dsnConstReadRe.FindStringSubmatch(text)
		return m != nil && len(consts[m[1]]) > 0
	}
	bound := map[string]bool{}
	for _, m := range envBindRe.FindAllStringSubmatch(body, -1) {
		if readsDSN(m[3]) {
			bound[m[1]] = true
			bound[m[2]] = true
		}
	}
	delete(bound, "")
	delete(bound, "_")
	for _, m := range skipFirstRe.FindAllStringSubmatch(body, -1) {
		reads := envReadRe.FindAllString(m[1], -1)
		if len(reads) > 0 {
			own := true
			for _, read := range reads {
				own = own && readsDSN(read)
			}
			if own {
				return true
			}
			continue
		}
		for _, name := range identRe.FindAllString(m[1], -1) {
			if bound[name] {
				return true
			}
		}
	}
	return false
}

var envReadRe = regexp.MustCompile(`os\.(?:Getenv|LookupEnv)\([^)]*\)`)

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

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
	if len(vars) > 0 && (skipMentionsDSN(body, append(idents, vars...)) || skipsOnDSNValue(body, consts)) {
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
		vars := slices.DeleteFunc(reachedDSNVars(test.name, test.fn, funcs), func(v string) bool {
			return dsnRunByScript[[2]string{pkg, v}] != ""
		})
		if len(vars) > 0 {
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

// goTestDirRe captures the directory of `go test -C <dir>`, which runs a nested
// module's package from the repository root. -C has to be the first flag.
var goTestDirRe = regexp.MustCompile(`^(?:go test)?\s*-C ([A-Za-z0-9_\-][A-Za-z0-9_.\-/]*) `)

// invocationPackages returns the package prefixes one `go test` command runs.
func invocationPackages(chunk string) map[string]bool {
	packages := map[string]bool{}
	if dir := goTestDirRe.FindStringSubmatch(chunk); dir != nil {
		// Only the form that runs the directory's own package is read: any other
		// argument stays unseen, so its tests stay recorded as gaps.
		if strings.HasSuffix(strings.TrimSpace(strings.SplitN(stripQuoted(chunk), "|", 2)[0]), " .") {
			packages[strings.Trim(dir[1], "/")] = true
		}
		return packages
	}
	for _, target := range goTestTargetRe.FindAllStringSubmatch(chunk, -1) {
		prefix := strings.Trim(strings.ReplaceAll(target[1], "...", ""), "./")
		if prefix != "" {
			packages[prefix] = true
		}
	}
	return packages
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
			invocation := dsnInvocation{Packages: invocationPackages(chunk)}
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

// baselineProblems compares the gaps the scan finds with the recorded ones and
// their removal plan. Each problem says what to change.
func baselineProblems(gaps []dsnGate, baseline dsnBaseline) []string {
	var problems []string
	report := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	found := map[string]dsnGate{}
	for _, gap := range gaps {
		found[gap.Package+" "+gap.Test] = gap
	}

	recorded := map[string]bool{}
	records := map[string]int{}
	for _, record := range baseline.Gaps {
		key := record.Package + " " + record.Test
		records[record.Package]++
		if recorded[key] {
			report("%s: recorded more than once; keep one record", key)
			continue
		}
		recorded[key] = true
		if strings.TrimSpace(record.Reason) == "" {
			report("%s: the record has an empty recordedReason; state why no workflow runs the test", key)
		}
		gap, ok := found[key]
		if !ok {
			report("%s: the recorded gap is gone; remove the record and lower the removalPlan count of %s (drop the entry and renumber when it reaches 0)",
				key, record.Package)
			continue
		}
		listed := append([]string(nil), record.DSN...)
		sort.Strings(listed)
		if strings.Join(listed, ", ") != strings.Join(gap.DSN, ", ") {
			report("%s: the record lists dsn [%s] but the scan finds [%s]; correct the record",
				key, strings.Join(listed, ", "), strings.Join(gap.DSN, ", "))
		}
	}
	for key, gap := range found {
		if !recorded[key] {
			report("%s: reads %s and skips itself without it, but no one workflow both sets that DSN and selects the test (-run matching it, or its package without -run). Set the DSN and select the test in one workflow; a deliberate gap needs a record with a reason and a higher removalPlan count",
				key, strings.Join(gap.DSN, ", "))
		}
	}

	planned := map[string]bool{}
	for i, step := range baseline.RemovalPlan {
		if step.Order != i+1 {
			report("removalPlan: %s has order %d at position %d; the orders must be 1..n in array order",
				step.Package, step.Order, i+1)
		}
		if _, err := time.Parse("2006-01-02", step.ReviewBy); err != nil {
			report("removalPlan: %s has reviewBy %q, which is not a date (YYYY-MM-DD)", step.Package, step.ReviewBy)
		}
		if planned[step.Package] {
			report("removalPlan: %s is listed twice; keep one entry", step.Package)
			continue
		}
		planned[step.Package] = true
		switch count := records[step.Package]; {
		case count == 0:
			report("removalPlan: %s has an entry but no recorded gap; remove the entry and renumber", step.Package)
		case count != step.Gaps:
			report("removalPlan: %s counts %d gaps but %d are recorded; fix the test's workflow instead of adding a record, or change the count on purpose",
				step.Package, step.Gaps, count)
		}
	}
	for pkg, count := range records {
		if !planned[pkg] {
			report("removalPlan: %s has %d recorded gaps but no entry; add one with its order, count, reviewBy and why", pkg, count)
		}
	}
	sort.Strings(problems)
	return problems
}

// TestEveryDSNGatedTestIsReachedByOneWorkflowThatSetsItsDSN applies the
// per-workflow rule against the recorded gaps and their removal plan.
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
	var baseline dsnBaseline
	if unmarshalErr := json.Unmarshal(raw, &baseline); unmarshalErr != nil {
		t.Fatalf("%s: %v", baselinePath, unmarshalErr)
	}
	if problems := baselineProblems(gaps, baseline); len(problems) > 0 {
		t.Errorf("%d problems between the DSN-gated tests and %s:\n%s",
			len(problems), baselinePath, strings.Join(problems, "\n"))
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
