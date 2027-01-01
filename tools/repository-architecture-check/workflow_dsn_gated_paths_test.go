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

// The companion check to TestDSNGatedTestsAreNamedByAWorkflow.
//
// Naming a DSN-gated test in `-run` is not enough when the job also filters on
// `paths:`: a pull request that changes only the test's file then never starts
// the job, so the `-run` entry is never consulted. #8286 B1 hit exactly that
// (#8458 added cmd/tei/cli_identity_collision_pg_test.go and its `-run`
// entry, while the `paths:` filter still named other files, so a change to
// that one file alone ran nothing). #8463 fixed the instance by hand; this
// check makes the next one fail where the change is made.
//
// It reads declarations, not results: whether a workflow names the test and
// whether the workflow's own `paths:` filter covers the file that declares it.

// pathEntryRe matches one `paths:` list entry: - 'literal' or - literal.
var pathEntryRe = regexp.MustCompile(`^\s*-\s+'([^']+)'\s*$`)

// reachabilityViolationRe reads the workflow and the test name back out of a
// violation line, so the baseline can be compared by name rather than by text.
var reachabilityViolationRe = regexp.MustCompile(`^(\S+\.yml) .*? selects (Test[A-Za-z0-9_]+) with -run`)

// gatedTestFilesIn returns the file that declares each DSN-gated test directly
// in dir.
func gatedTestFilesIn(dir string) (map[string]string, error) {
	gated := map[string]string{}
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	for _, path := range files {
		text, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		lines := strings.Split(string(text), "\n")
		for i := 0; i < len(lines); i++ {
			m := testFuncStartRe.FindStringSubmatch(lines[i])
			if m == nil {
				continue
			}
			var body strings.Builder
			j := i + 1
			for ; j < len(lines); j++ {
				if otherFuncStartRe.MatchString(lines[j]) {
					break
				}
				body.WriteString(lines[j])
				body.WriteString("\n")
			}
			i = j - 1
			if dsnGateRe.MatchString(body.String()) && skipRe.MatchString(body.String()) {
				gated[m[1]] = path
			}
		}
	}
	return gated, nil
}

// workflowPathsEntries returns the `paths:` entries of a workflow, and whether
// the workflow has a `paths:` filter at all. A workflow without the filter
// starts on every change, so it covers every file.
func workflowPathsEntries(text string) (entries []string, hasFilter bool) {
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		// The filter belongs to a trigger: `paths:` under on/pull_request or on/push.
		if trimmed != "paths:" && trimmed != "paths-ignore:" {
			continue
		}
		if trimmed == "paths-ignore:" {
			// An ignore filter is not a claim about which files start the job.
			continue
		}
		hasFilter = true
		for j := i + 1; j < len(lines); j++ {
			if m := pathEntryRe.FindStringSubmatch(lines[j]); m != nil {
				entries = append(entries, filepath.ToSlash(m[1]))
				continue
			}
			inner := strings.TrimSpace(lines[j])
			if inner == "" {
				continue
			}
			// A comment inside the list is not the end of the list. Two
			// workflows explain why `cmd/tei/**` is in the filter with a
			// comment placed before that entry; stopping at the comment read
			// only the entries above it and reported the package's own tests
			// as unreachable although the filter covered them.
			if strings.HasPrefix(inner, "#") {
				continue
			}
			break
		}
	}
	return entries, hasFilter
}

// pathsEntryCovers reports whether one `paths:` entry covers file (a slash path
// relative to the repository root). Only the two forms the workflows use are
// understood: an exact file, and a `dir/**` prefix.
func pathsEntryCovers(entry, file string) bool {
	if entry == file {
		return true
	}
	if strings.HasSuffix(entry, "/**") {
		prefix := strings.TrimSuffix(entry, "/**")
		return strings.HasPrefix(file, prefix+"/")
	}
	return false
}

// TestDSNGatedTestsAreInThePathsFilterOfTheWorkflowThatNamesThem reports every
// DSN-gated test that a workflow selects with `-run` while that workflow's own
// `paths:` filter cannot start it. A workflow with no `paths:` filter starts on
// every change and therefore covers every file.
func TestDSNGatedTestsAreInThePathsFilterOfTheWorkflowThatNamesThem(t *testing.T) {
	root := filepath.Join("..", "..")
	packages := []string{
		filepath.Join(root, "cmd", "tei"),
		filepath.Join(root, "internal", "driver", "validationread"),
		// Organization eligibility gates the shipped execution runner, so a
		// DSN-gated test added there must be covered by the workflow's paths
		// filter too: without this entry a change to only that file would not
		// start the workflow, and the -run entry would never be consulted.
		filepath.Join(root, "internal", "execution"),
	}

	type workflowShape struct {
		name    string
		names   map[string]bool
		entries []string
		hasPath bool
	}
	var workflows []workflowShape
	workflowByName := map[string]workflowShape{}
	for _, workflow := range readWorkflows(t, root) {
		entries, hasFilter := workflowPathsEntries(workflow.text)
		shape := workflowShape{
			name:    workflow.name,
			names:   workflowRunNames(workflow.text),
			entries: entries,
			hasPath: hasFilter,
		}
		workflows = append(workflows, shape)
		workflowByName[shape.name] = shape
	}

	var violations []string
	checked := 0
	for _, pkg := range packages {
		gated, err := gatedTestFilesIn(pkg)
		if err != nil {
			t.Fatal(err)
		}
		for name, path := range gated {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				t.Fatal(relErr)
			}
			rel = filepath.ToSlash(rel)
			var namedBy []string
			for _, workflow := range workflows {
				if workflow.names[name] {
					namedBy = append(namedBy, workflow.name)
				}
			}
			if len(namedBy) == 0 {
				// The other check owns "no workflow names it at all".
				continue
			}
			checked++
			reachable := false
			for _, workflow := range workflows {
				if !workflow.names[name] {
					continue
				}
				if workflow.hasPath == false {
					// No filter: the job starts on every change.
					reachable = true
					break
				}
				for _, entry := range workflow.entries {
					if pathsEntryCovers(entry, rel) {
						reachable = true
						break
					}
				}
				if reachable {
					break
				}
			}
			if !reachable {
				sort.Strings(namedBy)
				var namedWithFilters []string
				for _, name := range namedBy {
					shape := workflowByName[name]
					if shape.hasPath {
						namedWithFilters = append(namedWithFilters, name+" ("+strings.Join(shape.entries, ", ")+")")
					} else {
						namedWithFilters = append(namedWithFilters, name+" (no paths: filter)")
					}
				}
				violations = append(violations, fmt.Sprintf(
					"%s selects %s with -run, but its paths: filter does not cover %s, so a change to that file alone never starts the job",
					strings.Join(namedWithFilters, "; "), name, rel))
			}
		}
	}
	if checked == 0 {
		t.Fatal("no DSN-gated test is named by a workflow; the check would pass without reading any")
	}
	sort.Strings(violations)
	reportReachabilityAgainstBaseline(t, violations)
}

// baselineGap is one recorded reachability gap: a workflow that selects a test
// with -run while its paths: filter does not cover the file that declares it.
type baselineGap struct {
	Workflow string `json:"workflow"`
	Test     string `json:"test"`
}

// reportReachabilityAgainstBaseline compares today's gaps with the recorded
// ones. A gap that is not recorded fails the check (a new, unnoticed hole), and
// a recorded gap that no longer exists fails too: the baseline may shrink,
// never grow, so it cannot become a place where holes are parked.
func reportReachabilityAgainstBaseline(t *testing.T, violations []string) {
	t.Helper()
	baselinePath := filepath.Join("testdata", "workflow_reachability_baseline.json")
	raw, err := os.ReadFile(baselinePath)
	if err != nil {
		t.Fatalf("the baseline that records known reachability gaps is unreadable: %v", err)
	}
	var recorded struct {
		Gaps []baselineGap `json:"gaps"`
	}
	if unmarshalErr := json.Unmarshal(raw, &recorded); unmarshalErr != nil {
		t.Fatalf("%s: %v", baselinePath, unmarshalErr)
	}
	known := map[string]bool{}
	for _, gap := range recorded.Gaps {
		known[gap.Workflow+" "+gap.Test] = true
	}

	var unchecked []string
	var stale []string
	seen := map[string]bool{}
	for _, violation := range violations {
		m := reachabilityViolationRe.FindStringSubmatch(violation)
		if m == nil {
			t.Fatalf("the violation text changed and the baseline cannot read it: %s", violation)
		}
		key := m[1] + " " + m[2]
		seen[key] = true
		if !known[key] {
			unchecked = append(unchecked, violation)
		}
	}
	for key := range known {
		if !seen[key] {
			stale = append(stale, key)
		}
	}
	sort.Strings(stale)
	if len(unchecked) > 0 {
		t.Errorf("%d reachability gaps are not in the recorded baseline. Either fix the workflow's paths: filter (preferred) or, when the gap is a deliberate measurement, record it in %s with the reason:\n%s",
			len(unchecked), baselinePath, strings.Join(unchecked, "\n"))
	}
	if len(stale) > 0 {
		t.Errorf("%d recorded reachability gaps no longer exist. Remove them from %s so the baseline cannot hide a new gap behind an old one:\n%s",
			len(stale), baselinePath, strings.Join(stale, "\n"))
	}
}
