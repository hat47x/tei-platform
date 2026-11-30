// This file checks that a `-run` prefix that matches no test is reported.
//
// `go test -run '^TestFoo'` with a prefix that matches no test exits 0 and
// prints nothing. A misspelled prefix therefore reads as a passing gate: the
// step runs, the job is green, and the test the author meant is never run.
// workflow_required_names_test.go checks `^Name$` (anchored) names; a prefix
// (`^Name` without the trailing `$`) is not checked at all.
//
// The check is per step: the prefix must match a test in a package the same
// `go test` command names. A prefix that matches a test elsewhere in the module
// but not in that package still runs zero tests there, so a module-wide match
// would not be enough.
//
// The check reads the workflow text and the test function names. It does not
// run `go test` and does not judge whether the tests that do match are the ones
// the author meant.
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

// runPrefixMiss is one `-run` prefix that matches no test in the packages of
// the go test command that carries it.
type runPrefixMiss struct {
	workflow string
	packages []string
	prefix   string
}

// goTestCommandRe finds one logical `go test` command. A command may continue
// over physical lines with a trailing backslash, so the line endings are joined
// before matching.
var goTestCommandRe = regexp.MustCompile(`go test[^\n]*`)

// packageArgRe finds the `./pkg` package arguments of a go test command.
var packageArgRe = regexp.MustCompile(`\./([A-Za-z0-9_.\-/]+)`)

// runArgRe finds the -run expressions of a go test command.
var runArgRe = regexp.MustCompile(`-run ['"]([^'"]*)['"]`)

// plainPrefixRe matches one alternative that is a plain prefix: `^Name` with no
// trailing `$` and no regex group. A group such as `^TestE(22|24)` is skipped:
// its meaning is decided by the regex engine, not by a name prefix.
var plainPrefixRe = regexp.MustCompile(`^\^([A-Za-z0-9_]+)$`)

// testFuncNameRe is the declaration form of a test function.
var testFuncNameRe = regexp.MustCompile(`^func (Test[A-Za-z0-9_]+)\(`)

// testNamesByPackage maps a package directory to the test names it declares.
func testNamesByPackage(root string) (map[string]map[string]bool, error) {
	byPackage := map[string]map[string]bool{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		walkErr := filepath.Walk(filepath.Join(root, entry.Name()), func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil || info.IsDir() || !strings.HasSuffix(info.Name(), "_test.go") {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			rel, relErr := filepath.Rel(root, filepath.Dir(path))
			if relErr != nil {
				return relErr
			}
			dir := filepath.ToSlash(rel)
			names := byPackage[dir]
			if names == nil {
				names = map[string]bool{}
				byPackage[dir] = names
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if m := testFuncNameRe.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
					names[m[1]] = true
				}
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	return byPackage, nil
}

// joinCommandLines joins a shell command split across physical lines by a
// trailing backslash, so the package arguments and the -run expression of one
// `go test` land on the same logical line.
func joinCommandLines(text string) string {
	return regexp.MustCompile(`\\\n\s*`).ReplaceAllString(text, " ")
}

// runPrefixMissesIn returns the prefix misses of one workflow text, given the
// test names by package.
func runPrefixMissesIn(workflow, text string, byPackage map[string]map[string]bool) []runPrefixMiss {
	var misses []runPrefixMiss
	for _, command := range goTestCommandRe.FindAllString(joinCommandLines(text), -1) {
		var packages []string
		for _, m := range packageArgRe.FindAllStringSubmatch(command, -1) {
			packages = append(packages, strings.TrimSuffix(m[1], "/"))
		}
		if len(packages) == 0 {
			continue
		}
		for _, run := range runArgRe.FindAllStringSubmatch(command, -1) {
			for _, alternative := range strings.Split(run[1], "|") {
				m := plainPrefixRe.FindStringSubmatch(strings.TrimSpace(alternative))
				if m == nil {
					continue
				}
				prefix := m[1]
				matched := false
				for _, pkg := range packages {
					for name := range byPackage[pkg] {
						if strings.HasPrefix(name, prefix) {
							matched = true
							break
						}
					}
					if matched {
						break
					}
				}
				if !matched {
					misses = append(misses, runPrefixMiss{workflow: workflow, packages: packages, prefix: prefix})
				}
			}
		}
	}
	return misses
}

// runPrefixMisses returns every unanchored `-run` prefix in the repository's
// workflows whose own go test command names no package declaring a test with
// that prefix.
func runPrefixMisses(root string) ([]runPrefixMiss, error) {
	byPackage, err := testNamesByPackage(root)
	if err != nil {
		return nil, err
	}
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var misses []runPrefixMiss
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r", "")
		misses = append(misses, runPrefixMissesIn(filepath.Base(workflow), text, byPackage)...)
	}
	sort.Slice(misses, func(i, j int) bool {
		if misses[i].workflow != misses[j].workflow {
			return misses[i].workflow < misses[j].workflow
		}
		return misses[i].prefix < misses[j].prefix
	})
	return misses, nil
}

// TestRunPrefixesMatchSomeTest reports a `-run '^Name ...'` prefix that matches
// no test in the package the command names; such a step exits 0 and asserts
// nothing.
func TestRunPrefixesMatchSomeTest(t *testing.T) {
	root := filepath.Join("..", "..")
	misses, err := runPrefixMisses(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(misses) > 0 {
		var lines []string
		for _, miss := range misses {
			lines = append(lines, fmt.Sprintf("%s: -run の接頭辞 ^%s は ./%s の試験に一致しない（その step は 0 件で成功する）",
				miss.workflow, miss.prefix, strings.Join(miss.packages, ", ")))
		}
		t.Errorf("-run の接頭辞が何にも一致していません:\n%s", strings.Join(lines, "\n"))
	}
}

// The check has to fail on the shape it was written for: a typo'd prefix.
func TestRunPrefixDetectionFindsATypo(t *testing.T) {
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
	mustWrite("cmd/tei/reads_test.go",
		"package main\n\nfunc TestReadsTheRows(t *testing.T) {}\n")
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: go test -run '^TestReadz' ./cmd/tei\n")

	misses, err := runPrefixMisses(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(misses) != 1 {
		t.Fatalf("misses = %v, want the typo'd prefix", misses)
	}
	if misses[0].prefix != "TestReadz" {
		t.Fatalf("miss = %v, want TestReadz", misses[0])
	}

	// The correct prefix matches and is not reported.
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: go test -run '^TestReads' ./cmd/tei\n")
	misses, err = runPrefixMisses(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(misses) != 0 {
		t.Fatalf("a matching prefix was reported: %v", misses)
	}
}

// A prefix that matches a test in another package, but not in the package this
// command names, runs zero tests for that step. A module-wide match would
// wrongly accept it.
func TestARunPrefixMustMatchThePackageItRuns(t *testing.T) {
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
	mustWrite("internal/beta/beta_test.go", "package beta\n\nfunc TestBetaThing(t *testing.T) {}\n")
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n  j:\n    runs-on: ubuntu-24.04\n"+
			"    steps:\n      - run: go test -run '^TestAlpha' ./internal/beta\n")

	misses, err := runPrefixMisses(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(misses) != 1 || misses[0].prefix != "TestAlpha" {
		t.Fatalf("misses = %v, want ^TestAlpha against ./internal/beta", misses)
	}
	if len(misses[0].packages) != 1 || misses[0].packages[0] != "internal/beta" {
		t.Fatalf("packages = %v, want internal/beta", misses[0].packages)
	}
}

// An anchored name belongs to the other check; this check must not read it as a
// prefix. A regex group is skipped too.
func TestAnchoredAndGroupedRunNamesAreNotReadAsPrefixes(t *testing.T) {
	byPackage := map[string]map[string]bool{"internal/x": {"TestA": true}}
	text := "go test -run '^TestA$|^TestB$|^TestE(22|24)' ./internal/x\n"
	if got := runPrefixMissesIn("synthetic.yml", text, byPackage); len(got) != 0 {
		t.Fatalf("anchored or grouped alternatives were read as prefixes: %v", got)
	}
}
