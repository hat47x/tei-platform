// This file checks that a test a workflow names in `required=( … )` also gets
// the workflow started when a shared fixture it reads changes.
//
// workflow_required_path_coverage_test.go checks that the test's own *file* is
// in the workflow's `paths:`. That is not enough for a fixture: a test can live
// in cmd/tei/some_test.go and still read reference/workspace, so a change to the
// fixture starts no job and the required PASS is never re-checked for the
// change that broke it. That is what happened on main: #6290 declared a
// calendar-date column in reference/workspace, the postgres suite was not
// started by that change, and eight real-DB tests that copy the workspace broke
// unnoticed.
//
// The check reads two things it can see: the fixture directory literal a test
// builds (filepath.Join("..", "..", "reference", "workspace")), and the
// workflow's paths entries. It cannot see a fixture fetched through a helper
// that receives a root path, and it does not judge test results.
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
	// fixtureReadRe matches the argument list of one filepath.Join that builds
	// a path out of quoted segments. A join built from variables is not a
	// fixture this check can name.
	fixtureReadRe = regexp.MustCompile(`filepath\.Join\(((?:\s*"[^"]*"\s*,\s*)*"[^"]*"\s*)\)`)
	// quotedSegmentRe finds the quoted arguments of one Join.
	quotedSegmentRe = regexp.MustCompile(`"([^"]*)"`)
)

// sharedFixtureGap is one required test that reads a fixture no paths entry
// covers.
type sharedFixtureGap struct {
	workflow string
	name     string
	fixture  string
	file     string
}

// fixtureDirOfJoin resolves a filepath.Join argument list written inside
// packageDir to a repository-relative directory. `..` walks up one directory.
// It returns "" when the join does not name an existing directory outside the
// package, which keeps temporary and output paths out of the result.
func fixtureDirOfJoin(root, packageDir string, segments []string) string {
	// The Join is written inside the test file, so it starts at the package
	// directory: `filepath.Join("..", "..", "reference", "workspace")` in
	// cmd/tei names reference/workspace, because the first `..` leaves cmd/tei
	// and the second leaves cmd.
	base := packageDir
	var parts []string
	for _, segment := range segments {
		switch segment {
		case "..":
			base = filepath.Dir(base)
		case "", ".":
			continue
		default:
			parts = append(parts, segment)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	candidate := filepath.Join(root, base, filepath.Join(parts...))
	rel, err := filepath.Rel(root, candidate)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	rel = filepath.ToSlash(rel)
	info, err := os.Stat(candidate)
	if err != nil || !info.IsDir() {
		return ""
	}
	// A path inside the test's own package is the package's own testdata: it
	// changes with that package, which the file-level check already covers.
	pkg := filepath.ToSlash(packageDir)
	if rel == pkg || strings.HasPrefix(rel, pkg+"/") {
		return ""
	}
	return rel
}

// fixturesReadByFile returns every shared fixture directory a test file reads
// through a filepath.Join of literals, repository-relative.
func fixturesReadByFile(root, file string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return nil, err
	}
	packageDir := filepath.Dir(filepath.FromSlash(file))
	var fixtures []string
	for _, match := range fixtureReadRe.FindAllStringSubmatch(string(raw), -1) {
		var segments []string
		for _, quoted := range quotedSegmentRe.FindAllStringSubmatch(match[1], -1) {
			segments = append(segments, quoted[1])
		}
		if fixture := fixtureDirOfJoin(root, packageDir, segments); fixture != "" {
			fixtures = append(fixtures, fixture)
		}
	}
	return fixtures, nil
}

// pathsCoverDirectory reports whether a paths entry starts the workflow when a
// file under dir changes. A literal prefix, a directory without a trailing
// slash, and a glob that matches dir all count.
func pathsCoverDirectory(paths []string, dir string) bool {
	for _, entry := range paths {
		entry = strings.Trim(strings.TrimSpace(entry), "'\"")
		entry = strings.TrimPrefix(entry, "./")
		entry = strings.TrimSuffix(entry, "/")
		if entry == "" {
			continue
		}
		if entry == dir || strings.HasPrefix(entry, dir+"/") {
			return true
		}
		// A glob (`reference/*`, `**`) covers the directory when one of its
		// matches is below it.
		if matchSegments(strings.Split(entry, "/"), strings.Split(dir+"/placeholder", "/")) {
			return true
		}
	}
	return false
}

// requiredFixturesNotStartedByPaths returns one gap per required test that reads
// a shared fixture directory no paths entry of its workflow covers.
func requiredFixturesNotStartedByPaths(root string) ([]sharedFixtureGap, error) {
	byName, err := declaredTestFiles(root)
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
	var gaps []sharedFixtureGap
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		text := string(raw)
		names := requiredNamesOf(text)
		if len(names) == 0 {
			continue
		}
		paths, parsed := workflowPathsOf(text)
		if !parsed {
			// The on: block is unreadable, so this check cannot judge the
			// workflow's paths. #6320 registers such a workflow or fails.
			continue
		}
		if len(paths) == 0 {
			// A readable workflow with no paths filter starts on every change.
			continue
		}
		seen := make(map[string]bool, len(names))
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			files, exists := byName[name]
			if !exists {
				// Not a test function; reported by workflow_required_names_test.go.
				continue
			}
			for _, file := range files {
				fixtures, readErr := fixturesReadByFile(root, file)
				if readErr != nil {
					return nil, readErr
				}
				for _, fixture := range fixtures {
					if pathsCoverDirectory(paths, fixture) {
						continue
					}
					gaps = append(gaps, sharedFixtureGap{
						workflow: filepath.Base(workflow), name: name,
						fixture: fixture, file: file,
					})
				}
			}
		}
	}
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].workflow != gaps[j].workflow {
			return gaps[i].workflow < gaps[j].workflow
		}
		if gaps[i].name != gaps[j].name {
			return gaps[i].name < gaps[j].name
		}
		return gaps[i].fixture < gaps[j].fixture
	})
	return gaps, nil
}

// TestWorkflowRequiredTestsReadCoveredFixtures reports every required test that
// reads a shared fixture no paths entry of its workflow covers.
func TestWorkflowRequiredTestsReadCoveredFixtures(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := requiredFixturesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) > 0 {
		var lines []string
		for _, gap := range gaps {
			lines = append(lines, fmt.Sprintf("%s: %s（%s）は %s を読み込むが、paths に無い",
				gap.workflow, gap.name, gap.file, gap.fixture))
		}
		t.Errorf("required の試験が読む共有fixtureの変更で、workflow が起動しません:\n%s\n"+
			"fixture を paths へ足すか、required から外してください。", strings.Join(lines, "\n"))
	}
}

// The check has to fail on the shape it was written for: a required test whose
// own file is covered but whose fixture is not.
func TestSharedFixtureCoverageDetectsAGap(t *testing.T) {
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
	workflowWith := func(paths string) string {
		return "name: synthetic\non:\n  pull_request:\n    paths:\n" + paths +
			"jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: |\n" +
			"          required=(\n            'TestReadsSharedFixture'\n          )\n"
	}

	mustWrite("reference/shared/README.md", "# shared\n")
	mustWrite("cmd/tei/reads_fixture_test.go",
		"package main\n\nimport (\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n"+
			"func TestReadsSharedFixture(t *testing.T) {\n"+
			"\t_ = filepath.Join(\"..\", \"..\", \"reference\", \"shared\")\n}\n")
	mustWrite(".github/workflows/synthetic.yml", workflowWith("      - 'cmd/tei/reads_fixture_test.go'\n"))

	gaps, err := requiredFixturesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %v, want exactly reference/shared", gaps)
	}
	if gaps[0].fixture != "reference/shared" {
		t.Fatalf("gap = %v, want reference/shared", gaps[0])
	}

	// Covering the fixture satisfies the requirement.
	mustWrite(".github/workflows/synthetic.yml",
		workflowWith("      - 'cmd/tei/reads_fixture_test.go'\n      - 'reference/shared/**'\n"))
	gaps, err = requiredFixturesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a covered fixture was still reported: %v", gaps)
	}

	// A literal directory without the trailing glob also covers it.
	mustWrite(".github/workflows/synthetic.yml",
		workflowWith("      - 'cmd/tei/reads_fixture_test.go'\n      - 'reference/shared'\n"))
	gaps, err = requiredFixturesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a literal fixture path was still reported: %v", gaps)
	}
}

// The postgres suite after #6290: the real-DB tests copy reference/workspace,
// and the workflow must be started by a change to it.
func TestThePostgresSuiteIsStartedByReferenceWorkspaceChanges(t *testing.T) {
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
	mustWrite("reference/workspace/tei.workspace.yaml", "workspace: ws\nformatVersion: 1\n")
	mustWrite("cmd/tei/copies_workspace_test.go",
		"package main\n\nimport (\n\t\"path/filepath\"\n\t\"testing\"\n)\n\n"+
			"func TestCopiesReferenceWorkspace(t *testing.T) {\n"+
			"\t_ = filepath.Join(\"..\", \"..\", \"reference\", \"workspace\")\n}\n")
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  pull_request:\n    paths:\n"+
			"      - 'cmd/tei/copies_workspace_test.go'\n"+
			"      - 'reference/workspace/**'\n"+
			"jobs:\n  j:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: |\n"+
			"          required=(\n            'TestCopiesReferenceWorkspace'\n          )\n")

	gaps, err := requiredFixturesNotStartedByPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("reference/workspace/** should cover the workspace fixture: %v", gaps)
	}
}
