// This file checks that a test a job asserts with `required=( … )` is actually
// run somewhere in the same job.
//
// The required loop greps the job's log for `--- PASS: <name> (`. Every step in
// the job appends to that log, so the assertion covers the whole job — but only
// the job. A required test whose package no `go test` in that job names cannot
// appear in that log: either the job fails every time, or the log the assertion
// reads is not the one the test writes to. Neither is a state anyone wants, and
// nothing checked it.
//
// The required-name check (workflow_required_names_test.go) proves the name is a
// test function; this proves the job runs it. The two are the pair: a name that
// does not exist and a test that never runs are both silent greens until the
// assertion fires.
//
// The check reads the workflow text and the test function names. It does not run
// the workflow and does not judge whether the log the loop reads is the log every
// step writes to.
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

// workflowJob is one job of a workflow: its name and its body.
type workflowJob struct {
	name string
	body string
}

// workflowJobRe finds a job key at the two-space level under `jobs:`.
var workflowJobRe = regexp.MustCompile(`(?m)^  ([A-Za-z0-9_.-]+):`)

// requiredBlockRe finds a required=( … ) list in a job body.
var requiredBlockInJobRe = regexp.MustCompile(`(?s)required=\(\s*(.*?)\n\s*\)`)

// jobPackageArgRe finds the `./pkg` package arguments of one command.
var jobPackageArgRe = regexp.MustCompile(`\./([A-Za-z0-9_.\-/]+)`)

// goTestCommandInJobRe finds a logical `go test` command in a job body. The
// trailing backslash joins a command split over physical lines, so the package
// arguments and -run of one command stay together.
var goTestCommandInJobRe = regexp.MustCompile(`go test[^\n]*`)

// joinedCommandLines joins a shell command split across physical lines by a
// trailing backslash, so the packages of one `go test` land on the same line.
// (logicalLines in workflow_paths_test.go does the same; this file keeps its own
// name so the two checks can be read independently.)
func joinedCommandLines(text string) string {
	return regexp.MustCompile(`\\\n\s*`).ReplaceAllString(text, " ")
}

// jobsOf splits a workflow into its jobs, keyed by name at the two-space level.
// A workflow without a jobs: block has no jobs.
func jobsOf(text string) []workflowJob {
	at := regexp.MustCompile(`(?m)^jobs:\s*$`).FindStringIndex(text)
	if at == nil {
		return nil
	}
	head := text[at[1]:]
	marks := workflowJobRe.FindAllStringSubmatchIndex(head, -1)
	var jobs []workflowJob
	for i, mark := range marks {
		name := head[mark[2]:mark[3]]
		start := mark[0]
		end := len(head)
		if i+1 < len(marks) {
			end = marks[i+1][0]
		}
		jobs = append(jobs, workflowJob{name: name, body: head[start:end]})
	}
	return jobs
}

// jobPackage is one package pattern a job's `go test` names. subtree is true
// for `./pkg/...`, which runs every package below pkg; a bare `./pkg` runs only
// that package and its own _test.go files.
type jobPackage struct {
	path    string
	subtree bool
}

// packagesRunByJob returns the root-module packages a job's `go test` commands
// name. Only `go test` is read: `go vet ./pkg/...` and `gofmt -l pkg` name
// packages too, and counting them would let a required test look run when
// nothing runs it.
func packagesRunByJob(body string) []jobPackage {
	var pkgs []jobPackage
	for _, command := range goTestCommandInJobRe.FindAllString(joinedCommandLines(body), -1) {
		for _, m := range jobPackageArgRe.FindAllStringSubmatch(command, -1) {
			raw := strings.TrimSuffix(m[1], "/")
			subtree := strings.HasSuffix(raw, "...")
			p := strings.TrimSuffix(raw, "...")
			p = strings.TrimSuffix(p, "/")
			if p != "" {
				pkgs = append(pkgs, jobPackage{path: p, subtree: subtree})
			}
		}
	}
	return pkgs
}

// jobCoversPackage reports whether one package pattern a job runs covers
// target. A bare package pattern runs only that package: `go test ./a` does not
// run ./a/b, so it cannot satisfy a required test declared under ./a/b.
func jobCoversPackage(run jobPackage, target string) bool {
	if run.path == target {
		return true
	}
	return run.subtree && strings.HasPrefix(target, run.path+"/")
}

// requiredRunGap is one required test that the asserting job never runs.
type requiredRunGap struct {
	workflow string
	job      string
	name     string
	packages []string
}

// requiredTestsNotRunInJob returns every required test whose declaring packages
// no `go test` in the same job names.
func requiredTestsNotRunInJob(root string) ([]requiredRunGap, error) {
	byPackage, err := testNamesByPackage(root)
	if err != nil {
		return nil, err
	}
	// name -> packages
	packagesOfName := map[string][]string{}
	for pkg, names := range byPackage {
		for name := range names {
			packagesOfName[name] = append(packagesOfName[name], pkg)
		}
	}
	workflows, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(workflows) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	var gaps []requiredRunGap
	for _, workflow := range workflows {
		raw, err := os.ReadFile(workflow)
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r", "")
		for _, job := range jobsOf(text) {
			blocks := requiredBlockInJobRe.FindAllStringSubmatch(job.body, -1)
			if len(blocks) == 0 {
				continue
			}
			pkgsRun := packagesRunByJob(job.body)
			for _, block := range blocks {
				for _, match := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(block[1], -1) {
					name := match[1]
					if at := strings.Index(name, "/"); at >= 0 {
						name = name[:at]
					}
					packages, exists := packagesOfName[name]
					if !exists {
						// A name that is not a test function is reported by
						// workflow_required_names_test.go.
						continue
					}
					run := false
					for _, pkg := range packages {
						for _, runPkg := range pkgsRun {
							if jobCoversPackage(runPkg, pkg) {
								run = true
								break
							}
						}
						if run {
							break
						}
					}
					if !run {
						gaps = append(gaps, requiredRunGap{
							workflow: filepath.Base(workflow), job: job.name,
							name: name, packages: packages,
						})
					}
				}
			}
		}
	}
	sort.Slice(gaps, func(i, j int) bool {
		if gaps[i].workflow != gaps[j].workflow {
			return gaps[i].workflow < gaps[j].workflow
		}
		if gaps[i].job != gaps[j].job {
			return gaps[i].job < gaps[j].job
		}
		return gaps[i].name < gaps[j].name
	})
	return gaps, nil
}

// TestRequiredTestsRunInTheJobThatAssertsThem reports a required test that the
// asserting job never runs.
func TestRequiredTestsRunInTheJobThatAssertsThem(t *testing.T) {
	root := filepath.Join("..", "..")
	gaps, err := requiredTestsNotRunInJob(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) > 0 {
		var lines []string
		for _, gap := range gaps {
			lines = append(lines, fmt.Sprintf("%s job %s: %s は ./%s にあるが、この job の go test はその package を走らせない",
				gap.workflow, gap.job, gap.name, strings.Join(gap.packages, ", ./")))
		}
		t.Errorf("required の試験が、それを断言する job で走っていません:\n%s", strings.Join(lines, "\n"))
	}
}

// The check has to fail on the shape it was written for: a required test whose
// package another job runs.
func TestRequiredRunDetectionFindsATestInAnotherJob(t *testing.T) {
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
		"name: synthetic\non:\n  push:\njobs:\n"+
			"  alpha-job:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: go test ./internal/alpha | tee -a \"$log\"\n"+
			"  beta-job:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: go test ./internal/beta | tee -a \"$log\"\n"+
			"      - run: |\n          required=(\n            'TestAlphaThing'\n            'TestBetaThing'\n          )\n")

	gaps, err := requiredTestsNotRunInJob(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 1 {
		t.Fatalf("gaps = %v, want exactly TestAlphaThing", gaps)
	}
	if gaps[0].name != "TestAlphaThing" || gaps[0].job != "beta-job" {
		t.Fatalf("gap = %v, want TestAlphaThing in beta-job", gaps[0])
	}

	// A subtree pattern covers the package: ./internal/... runs both.
	mustWrite(".github/workflows/synthetic.yml",
		"name: synthetic\non:\n  push:\njobs:\n"+
			"  both:\n    runs-on: ubuntu-24.04\n    steps:\n"+
			"      - run: go test ./internal/... | tee -a \"$log\"\n"+
			"      - run: |\n          required=(\n            'TestAlphaThing'\n            'TestBetaThing'\n          )\n")
	gaps, err = requiredTestsNotRunInJob(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a subtree pattern did not cover the packages: %v", gaps)
	}
}

// A workflow without a jobs: block has no job to assert anything; the check
// must not report the whole file as a gap.
func TestAWorkflowWithoutJobsIsNotReported(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "workflows", "no-jobs.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("name: no-jobs\non:\n  push:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gaps, err := requiredTestsNotRunInJob(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(gaps) != 0 {
		t.Fatalf("a workflow without jobs reported gaps: %v", gaps)
	}
}
