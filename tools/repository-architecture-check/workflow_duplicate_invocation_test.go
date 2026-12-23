package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A go test invocation appears once per workload in a workflow. When the same
// test is started by two invocations, it runs twice, and every receipt a job
// counts by grepping the log doubles.
//
// Measured: a merge of two branches that had both edited the same `go test -run`
// line left **both** versions of the line in place. CI then reported
//
//	Chrome DOM receipts: 12; expected six
//
// because the before/after × three-orders test ran twice — 6 receipts became 12.
// Nothing in the repository noticed; the failure was found only by reading the
// CI log, and it presented as "the test is flaky" rather than "the workflow says
// the same thing twice".
//
// The test is identified by the package its command runs plus its name. Two
// steps that run different packages may legitimately both name the same test
// (the domain toolkits each have a TestTheSameInputProducesTheSameBytes), so a
// name-only rule would report a duplicate that does not run twice. The pairing
// rule lives in duplicateInvocations.

// TestNoTestIsStartedByTwoInvocations applies the pairing rule to each workflow
// against the recorded shrink-only baseline.
func TestNoTestIsStartedByTwoInvocations(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*"))
	if err != nil {
		t.Fatal(err)
	}
	var measured []duplicateFinding
	for _, path := range files {
		name := filepath.Base(path)
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(body), "\r\n", "\n")
		measured = append(measured, measuredDuplicateFindings(text, name)...)
	}
	recorded, err := loadDuplicateBaseline(duplicateBaselinePath(root))
	if err != nil {
		t.Fatalf("read the duplicate baseline: %v", err)
	}
	extra, stale := compareDuplicateFindings(measured, recorded)
	for _, f := range extra {
		t.Errorf("%s starts %s in %s twice; a test selected twice runs twice and doubles every receipt the job counts (record it only if the duplicate is deliberate, or remove one invocation)", f.Workflow, f.Test, f.Package)
	}
	for _, f := range stale {
		t.Errorf("%s now selects %s in %s once; the recorded duplicate is gone, so delete its baseline entry", f.Workflow, f.Test, f.Package)
	}
	if len(extra) == 0 && len(stale) == 0 && len(measured) != len(recorded) {
		t.Fatalf("measured %d duplicates but recorded %d; the comparison is not keeping the two sets aligned", len(measured), len(recorded))
	}
}

// The same name in two packages is two different tests: each command runs one
// package, so neither test runs twice.
func TestDuplicateRuleAllowsTheSameNameInAnotherPackage(t *testing.T) {
	text := strings.Join([]string{
		"      - run: |",
		"          go test ./tools/reference-solver-enumeration -run '^TestTheSameInputProducesTheSameBytes$' \\",
		"            | tee -a \"$log\"",
		"      - run: |",
		"          go test ./tools/reference-doe-full-factorial -run '^TestTheSameInputProducesTheSameBytes$' \\",
		"            | tee -a \"$log\"",
	}, "\n")
	if problems := duplicateInvocations(text); len(problems) != 0 {
		t.Fatalf("two packages naming the same test were reported as duplicates: %v", problems)
	}
}

// The same package selecting the same test twice is the duplicate the guard
// exists for, including when one command folds -run onto its first line.
func TestDuplicateRuleReportsTheSamePackageTwice(t *testing.T) {
	text := strings.Join([]string{
		"      - run: |",
		"          go test -count=1 -v -run '^TestDoubled$' ./internal/driver | tee -a \"$log\"",
		"      - run: |",
		"          go test -count=1 -v -run '^TestDoubled$|^TestOther$' \\",
		"            ./internal/driver | tee -a \"$log\"",
	}, "\n")
	problems := duplicateInvocations(text)
	if len(problems) != 1 || !strings.Contains(problems[0], "internal/driver TestDoubled") {
		t.Fatalf("a test selected twice in one package was not reported: %v", problems)
	}
}

// Whole-package runs overlapping selections are reported by wholePackageOverlaps
// (not failed): removing such a step is a design decision for its owner.
func TestWholePackageOverlapsAreReported(t *testing.T) {
	text := strings.Join([]string{
		"      - run: |",
		"          go test -count=1 ./internal/driver | tee -a \"$log\"",
		"      - run: |",
		"          go test -count=1 -run '^TestDoubled$' ./internal/driver | tee -a \"$log\"",
	}, "\n")
	problems := wholePackageOverlaps(text)
	if len(problems) != 1 || !strings.Contains(problems[0], "internal/driver selects") {
		t.Fatalf("a whole-package run plus a selection was not reported: %v", problems)
	}
}

// A command that appears only in a comment is prose, not an invocation; it must
// neither count as a duplicate nor as a whole-package run.
func TestCommentedCommandsAreNotInvocations(t *testing.T) {
	text := strings.Join([]string{
		"      - run: |",
		"          # previously: go test -run '^TestDoubled$' ./internal/driver",
		"          # previously: go test ./internal/driver",
		"          go test -count=1 -run '^TestDoubled$' ./internal/driver | tee -a \"$log\"",
	}, "\n")
	if problems := duplicateInvocations(text); len(problems) != 0 {
		t.Fatalf("a commented invocation was reported as a duplicate: %v", problems)
	}
	if problems := wholePackageOverlaps(text); len(problems) != 0 {
		t.Fatalf("a commented invocation was reported as a whole-package run: %v", problems)
	}
}
