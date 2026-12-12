package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The expectations here are written from the marker grammar and the catalog's
// expanded test list, not from Generate's output: reading the output back would
// let the rule it claims to pin change underneath the test.

const generateIndent = "          "

// generateFixture is a workflow body with one marked region whose command states
// a timeout and a package, so the shape read from the body is exercised.
func generateFixture() string {
	return strings.Join([]string{
		"      - name: suites",
		"        shell: bash",
		"        run: |",
		"          set -euo pipefail",
		generateIndent + `log="$RUNNER_TEMP/go-test.log"`,
		generateIndent + `# BEGIN generated: ci-selection run "TestB|TestA"`,
		generateIndent + `go test -count=1 -v -timeout 15m -run 'TestB|TestA' \`,
		generateIndent + `  ./cmd/tei | tee -a "$log"`,
		generateIndent + `# END generated: ci-selection run "TestB|TestA"`,
		generateIndent + `grep -Fq -- "--- PASS: TestA" "$log"`,
		"",
	}, "\n")
}

// TestGenerateEmitsTheAnchoredSortedExpression is the core rule: the catalog's
// tests decide the expression, sorted and anchored, and the marker names the
// generated expression so the next run finds the region.
func TestGenerateEmitsTheAnchoredSortedExpression(t *testing.T) {
	selections := []selection{{
		Workflow: "tei-postgres-unrun-suites-ci.yml",
		Pattern:  "TestB|TestA",
		Tests:    []string{"TestFooBar", "TestB", "TestA"},
	}}
	generated, err := Generate(generateFixture(), selections)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	want := "^TestA$|^TestB$|^TestFooBar$"
	if !strings.Contains(generated, "-run '"+want+`'`) {
		t.Fatalf("the generated expression is not %q:\n%s", want, generated)
	}
	if !strings.Contains(generated, beginPrefix+`"`+want+`"`) {
		t.Fatalf("the marker does not name the generated expression:\n%s", generated)
	}
	if !strings.Contains(generated, "go test -count=1 -v -timeout 15m") {
		t.Fatalf("the timeout the body stated was not carried:\n%s", generated)
	}
	if !strings.Contains(generated, generateIndent+"  ./cmd/tei | tee -a \"$log\"") {
		t.Fatalf("the package the body stated was not carried:\n%s", generated)
	}
}

// TestGenerateReachesAFixedPoint is the property that makes `-write` safe to
// run twice: the second pass finds the region by the new marker and produces
// the same text.
func TestGenerateReachesAFixedPoint(t *testing.T) {
	selections := []selection{{
		Workflow: "tei-postgres-unrun-suites-ci.yml",
		Pattern:  "TestB|TestA",
		Tests:    []string{"TestB", "TestA"},
	}}
	first, err := Generate(generateFixture(), selections)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	// The catalog is rebuilt from the generated workflow, so the second pass
	// reads the canonical pattern and the same tests.
	second := []selection{{
		Workflow: "tei-postgres-unrun-suites-ci.yml",
		Pattern:  canonicalExpression(selections[0].Tests),
		Tests:    selections[0].Tests,
	}}
	again, err := Generate(first, second)
	if err != nil {
		t.Fatalf("generate again: %v", err)
	}
	if first != again {
		t.Fatalf("generating twice changed the text:\nfirst:\n%s\nsecond:\n%s", first, again)
	}
}

// TestGenerateLeavesTheRestOfTheBodyAlone keeps the migration promise: only the
// marked command is rewritten.
func TestGenerateLeavesTheRestOfTheBodyAlone(t *testing.T) {
	selections := []selection{{Pattern: "TestB|TestA", Tests: []string{"TestB", "TestA"}}}
	generated, err := Generate(generateFixture(), selections)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	for _, line := range []string{
		"          set -euo pipefail",
		`          log="$RUNNER_TEMP/go-test.log"`,
		`          grep -Fq -- "--- PASS: TestA" "$log"`,
	} {
		if !strings.Contains(generated, line+"\n") {
			t.Fatalf("a line outside the region was changed or dropped: %q", line)
		}
	}
}

// TestGenerateRefusesAnUnknownPattern is the negative control: a region whose
// pattern the catalog does not hold cannot be regenerated, so it must be an
// error rather than a silent skip.
func TestGenerateRefusesAnUnknownPattern(t *testing.T) {
	if _, err := Generate(generateFixture(), []selection{{Pattern: "TestA", Tests: []string{"TestA"}}}); err == nil {
		t.Fatal("a region naming a pattern the catalog does not hold was generated")
	}
}

// TestGenerateRefusesAnUnpairedRegion keeps a malformed workflow from being
// rewritten.
func TestGenerateRefusesAnUnpairedRegion(t *testing.T) {
	unterminated := strings.Replace(generateFixture(),
		generateIndent+`# END generated: ci-selection run "TestB|TestA"`+"\n", "", 1)
	if unterminated == generateFixture() {
		t.Fatal("the fixture did not change; the negative control is not set up")
	}
	selections := []selection{{Pattern: "TestB|TestA", Tests: []string{"TestB", "TestA"}}}
	if _, err := Generate(unterminated, selections); err == nil {
		t.Fatal("an unterminated region was accepted")
	}
}

// TestGenerateRefusesARegionWithoutAShape keeps the generator honest about what
// it reads from the body: a region whose command states no timeout or package
// cannot be regenerated faithfully.
func TestGenerateRefusesARegionWithoutAShape(t *testing.T) {
	noTimeout := strings.Replace(generateFixture(), "-timeout 15m ", "", 1)
	selections := []selection{{Pattern: "TestB|TestA", Tests: []string{"TestB", "TestA"}}}
	if _, err := Generate(noTimeout, selections); err == nil {
		t.Fatal("a region whose command states no timeout was generated")
	}
}

// TestCanonicalExpressionAnchorsEveryName pins the expression rule directly.
func TestCanonicalExpressionAnchorsEveryName(t *testing.T) {
	expression := canonicalExpression([]string{"TestZ", "TestA"})
	if expression != "^TestA$|^TestZ$" {
		t.Fatalf("canonical expression=%q, want ^TestA$|^TestZ$", expression)
	}
}

// TestCommittedWorkflowsMatchTheGeneratedSelections is the guard the issue asks
// for: every marked region in a committed workflow must equal what the catalog
// generates, so a hand edit inside a region fails instead of drifting silently.
func TestCommittedWorkflowsMatchTheGeneratedSelections(t *testing.T) {
	root := filepath.Join("..", "..")
	built, _, err := build(root)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	byWorkflow := map[string][]selection{}
	marked := map[string]bool{}
	for _, part := range built.Selections {
		byWorkflow[part.Workflow] = append(byWorkflow[part.Workflow], part)
	}
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read %s: %v", path, readErr)
		}
		body := string(raw)
		if !strings.Contains(body, beginPrefix) {
			continue
		}
		workflow := filepath.Base(path)
		marked[workflow] = true
		generated, genErr := Generate(body, byWorkflow[workflow])
		if genErr != nil {
			t.Fatalf("%s: %v", workflow, genErr)
		}
		if generated != body {
			t.Fatalf("%s differs from what the catalog generates; run:\n  go run ./tools/repository-ci-selection -generate -catalog-out tools/repository-ci-selection/testdata/ci-selection-catalog.json", workflow)
		}
	}
	if len(marked) == 0 {
		t.Fatal("no workflow carries a generated region; the guard would pass without checking anything")
	}
}
