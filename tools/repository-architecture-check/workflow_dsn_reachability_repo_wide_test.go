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

// The repo-wide reachability check for DSN-gated tests (#8494).
//
// The older TestDSNGatedTestsAreNamedByAWorkflow reads two packages and asks
// whether a workflow's `-run` argument contains the test's name as a word. Two
// things are wrong with that as a general rule:
//
//   - 40 packages hold DSN-gated tests, so 38 of them were never read;
//   - `-run` is a regular expression, and a workflow can compose names from
//     fragments: `-run '^(TestOrgAxisAsOf(ActualPostgres|RevisionKeyCandidate)OptIn)$'`
//     names two tests that no word extraction sees.
//
// This check states the general rule: a DSN-gated test is reachable when some
// workflow that sets a PostgreSQL DSN either matches it with a `-run` pattern
// (evaluated as the regular expression `go test` evaluates, so composed names
// work), or runs `go test` on the test's package without any `-run`.
//
// Measured on 2026-12-12 (strict: the test itself reads the DSN): 141 gated
// tests in 20 packages, 1 gap. The gaps are recorded in testdata/dsn_reachability_baseline.json:
// a new gap fails here, and a recorded gap that disappears also fails, so the
// file can only shrink.

// dsnEnvRe finds a PostgreSQL DSN variable a workflow sets or passes.
var dsnEnvRe = regexp.MustCompile(`TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN`)

// dsnReadRe finds a test that actually reads the DSN. A test can mention
// the variable name without gating on it (reader_source_test.go asserts that
// the generated reader names "TEI_TARGET_PG_DSN"), and counting that mention
// would report a gap where the skip is about a missing fixture, not a missing
// DSN.
var dsnReadRe = regexp.MustCompile(`(?:os\.Getenv|os\.LookupEnv)\("(TEI[A-Za-z0-9_]*_PG_DSN|POSTGRES_DSN)"\)`)

// goTestChunkRe captures one `go test` invocation, allowing shell line
// continuations.
var goTestChunkRe = regexp.MustCompile(`go test((?:[^\n\\]|\\\n)*)`)

// goTestTargetRe finds a package target in a `go test` chunk. The class takes
// the whole path: without "/" the target ./cmd/tei would be read as `cmd`.
var goTestTargetRe = regexp.MustCompile(`\./((?:[A-Za-z0-9_.\-]|\*|/)+)`)

type dsnReachGap struct {
	Package string `json:"package"`
	Test    string `json:"test"`
}

// dsnReachability returns the gaps: gated tests that no DSN-setting workflow
// reaches, and whether any workflow sets a DSN at all.
func dsnReachability(root string) (gaps []dsnReachGap, anyDSN bool, err error) {
	patterns := make([]*regexp.Regexp, 0, 64)
	covered := map[string]bool{}

	workflowDir := filepath.Join(root, ".github", "workflows")
	workflows, globErr := filepath.Glob(filepath.Join(workflowDir, "*.yml"))
	if globErr != nil {
		return nil, false, globErr
	}
	for _, path := range workflows {
		text, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, false, readErr
		}
		body := string(text)
		if !dsnEnvRe.MatchString(body) {
			continue
		}
		anyDSN = true
		for _, m := range runListRe.FindAllStringSubmatch(body, -1) {
			compiled, compileErr := regexp.Compile(m[1])
			if compileErr != nil {
				// An unparsable pattern is the workflow's problem, not this
				// check's; skip it and let the workflow's own CI complain.
				continue
			}
			patterns = append(patterns, compiled)
		}
		for _, m := range goTestChunkRe.FindAllStringSubmatch(body, -1) {
			chunk := m[1]
			if strings.Contains(chunk, "-run") {
				continue
			}
			for _, tgt := range goTestTargetRe.FindAllStringSubmatch(chunk, -1) {
				prefix := tgt[1]
				prefix = strings.ReplaceAll(prefix, "...", "")
				prefix = strings.Trim(prefix, "./")
				if prefix != "" {
					covered[prefix] = true
				}
			}
		}
	}

	gated, gatedErr := gatedTestsRepoWide(root)
	if gatedErr != nil {
		return nil, anyDSN, gatedErr
	}
	for test, pkg := range gated {
		named := false
		for _, pattern := range patterns {
			if pattern.MatchString(test) {
				named = true
				break
			}
		}
		if named {
			continue
		}
		wholesale := false
		for prefix := range covered {
			if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
				wholesale = true
				break
			}
		}
		if wholesale {
			continue
		}
		gaps = append(gaps, dsnReachGap{Package: pkg, Test: test})
	}
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].Package != gaps[j].Package {
			return gaps[i].Package < gaps[j].Package
		}
		return gaps[i].Test < gaps[j].Test
	})
	return gaps, anyDSN, nil
}

// gatedTestsRepoWide returns every DSN-gated top-level test in the repository,
// mapped to its package directory.
func gatedTestsRepoWide(root string) (map[string]string, error) {
	gated := map[string]string{}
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
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		text, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		body := string(text)
		if !dsnReadRe.MatchString(body) || !skipRe.MatchString(body) {
			return nil
		}
		pkg, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		pkg = filepath.ToSlash(pkg)
		lines := strings.Split(body, "\n")
		for i := 0; i < len(lines); i++ {
			m := testFuncStartRe.FindStringSubmatch(lines[i])
			if m == nil {
				continue
			}
			var fn strings.Builder
			j := i + 1
			for ; j < len(lines); j++ {
				if otherFuncStartRe.MatchString(lines[j]) {
					break
				}
				fn.WriteString(lines[j])
				fn.WriteString("\n")
			}
			i = j - 1
			if dsnReadRe.MatchString(fn.String()) && skipRe.MatchString(fn.String()) {
				gated[m[1]] = pkg
			}
		}
		return nil
	})
	return gated, walkErr
}

// TestEveryDSNGatedTestIsReachableFromAWorkflowThatSetsTheDSN compares today's
// gaps with the recorded ones. A gap that is not recorded fails, and a recorded
// gap that no longer exists also fails: the baseline may shrink, never grow.
func TestEveryDSNGatedTestIsReachableFromAWorkflowThatSetsTheDSN(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, anyDSN, err := dsnReachability(root)
	if err != nil {
		t.Fatal(err)
	}
	if !anyDSN {
		t.Fatal("no workflow sets a PostgreSQL DSN; the check would pass by accident")
	}

	baselinePath := filepath.Join("testdata", "dsn_reachability_baseline.json")
	raw, readErr := os.ReadFile(baselinePath)
	if readErr != nil {
		t.Fatalf("the baseline of known unreachable DSN-gated tests is unreadable: %v", readErr)
	}
	var baseline struct {
		Gaps []dsnReachGap `json:"gaps"`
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
				"%s: %s skips itself unless a PostgreSQL DSN is set, but no DSN-setting workflow matches it with -run (evaluated as a regular expression) or runs ./%s without -run",
				gap.Package, gap.Test, gap.Package))
		}
	}
	var stale []string
	for key := range known {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(unreported) > 0 {
		t.Errorf("%d DSN-gated tests are unreachable from any workflow that sets the DSN. Register them in a DSN-setting workflow, or record the deliberate gap in %s:\n%s",
			len(unreported), baselinePath, strings.Join(unreported, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("%d recorded gaps no longer exist. Remove them from %s so the baseline cannot hide a new gap behind an old one:\n%s",
			len(stale), baselinePath, strings.Join(stale, "\n"))
	}
}
