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
	generated, err := Generate(generateFixture(), selections, nil)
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

// A step that spreads its invocation over continued lines and merges stderr into
// its log keeps both meanings after migration: generation folds the lines into
// the two-line shape, keeps the flags it read, and keeps the stderr redirect.
func TestGenerateKeepsTheStderrRedirectTheBodyStated(t *testing.T) {
	selections := []selection{{
		Workflow: "tei-graph-declarations-postgres-ci.yml",
		Pattern:  "TestWithStderr",
		Tests:    []string{"TestWithStderr"},
	}}
	body := strings.Join([]string{
		"      - name: suites",
		"        shell: bash",
		"        run: |",
		"          set -euo pipefail",
		generateIndent + `log="$RUNNER_TEMP/go-test.log"`,
		generateIndent + `# BEGIN generated: ci-selection run "TestWithStderr"`,
		generateIndent + `go test -count=1 -v -timeout 10m \`,
		generateIndent + `  -run 'TestWithStderr' \`,
		generateIndent + `  ./tools/reference-graph-declarations 2>&1 | tee "$log"`,
		generateIndent + `# END generated: ci-selection run "TestWithStderr"`,
		"",
	}, "\n")
	generated, err := Generate(body, selections, nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	wantCommand := generateIndent + "go test -count=1 -v -timeout 10m -run '^TestWithStderr$' \\"
	if !strings.Contains(generated, wantCommand) {
		t.Fatalf("the invocation was not folded onto one command line:\n%s", generated)
	}
	if !strings.Contains(generated, generateIndent+`  ./tools/reference-graph-declarations 2>&1 | tee -a "$log"`) {
		t.Fatalf("the stderr redirect was dropped and only the log changed:\n%s", generated)
	}
}

func TestGeneratePreservesEachInvocationWithTheSameSelector(t *testing.T) {
	first := generateFixture()
	second := strings.NewReplacer("name: suites", "name: race suites", "-count=1", "-race -count=2", "15m", "5m", "./cmd/tei", "./internal/execution").Replace(first)
	got, err := Generate(first+second, []selection{{Pattern: "TestB|TestA", Tests: []string{"TestA", "TestB"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ReplaceAll(first+second, "TestB|TestA", "^TestA$|^TestB$")
	if got != want {
		t.Fatalf("generation changed more than the selector:\n%s", got)
	}
}

func TestGenerateRejectsMismatchedCommandSelector(t *testing.T) {
	body := strings.Replace(generateFixture(), "-run 'TestB|TestA'", "-run 'TestDifferent'", 1)
	if _, err := Generate(body, []selection{{Pattern: "TestB|TestA", Tests: []string{"TestA", "TestB"}}}, nil); err == nil {
		t.Fatal("generator accepted a command whose selector disagrees with its marker")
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
	first, err := Generate(generateFixture(), selections, nil)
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
	again, err := Generate(first, second, nil)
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
	generated, err := Generate(generateFixture(), selections, nil)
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
	if _, err := Generate(generateFixture(), []selection{{Pattern: "TestA", Tests: []string{"TestA"}}}, nil); err == nil {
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
	if _, err := Generate(unterminated, selections, nil); err == nil {
		t.Fatal("an unterminated region was accepted")
	}
}

// TestGenerateRefusesARegionWithoutAShape keeps the generator honest about what
// it reads from the body: a region whose command states no package cannot be
// regenerated faithfully. A missing -timeout is not a shape failure — it is a
// flag the body simply does not state, and migration carries that absence.
func TestGenerateRefusesARegionWithoutAShape(t *testing.T) {
	noPackage := strings.Replace(generateFixture(), "\n"+generateIndent+`  ./cmd/tei | tee -a "$log"`, "", 1)
	if noPackage == generateFixture() {
		t.Fatal("the fixture did not change; the negative control is not set up")
	}
	selections := []selection{{Pattern: "TestB|TestA", Tests: []string{"TestB", "TestA"}}}
	if _, err := Generate(noPackage, selections, nil); err == nil {
		t.Fatal("a region whose command states no package was generated")
	}
}

// A missing -timeout is carried as missing: migration may not add a bound the
// step did not have, and may not drop one it had.
func TestGenerateKeepsAMissingTimeout(t *testing.T) {
	noTimeout := strings.Replace(generateFixture(), "-timeout 15m ", "", 1)
	selections := []selection{{Pattern: "TestB|TestA", Tests: []string{"TestB", "TestA"}}}
	generated, err := Generate(noTimeout, selections, nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if strings.Contains(generated, "-timeout ") {
		t.Fatalf("a timeout the body did not state was invented:\n%s", generated)
	}
	if !strings.Contains(generated, "-run '^TestA$|^TestB$'") {
		t.Fatalf("the selector was not canonicalised:\n%s", generated)
	}
}

// A one-line `go test ... | tee "$log"` step is folded into the two-line region;
// its mtime flags and package are carried, and the tee becomes append.
func TestGenerateMigratesASingleLineStep(t *testing.T) {
	body := strings.Join([]string{
		"      - name: suites",
		"        shell: bash",
		"        run: |",
		"          set -euo pipefail",
		generateIndent + `log="$RUNNER_TEMP/one-line.log"`,
		generateIndent + `# BEGIN generated: ci-selection run "TestSingle"`,
		generateIndent + `go test -race -count=3 -v ./internal/execution -run 'TestSingle' | tee "$log"`,
		generateIndent + `# END generated: ci-selection run "TestSingle"`,
		"",
	}, "\n")
	selections := []selection{{
		Workflow: "tei-auth-security-postgres-ci.yml",
		Pattern:  "TestSingle",
		Tests:    []string{"TestSingle"},
	}}
	generated, err := Generate(body, selections, nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if !strings.Contains(generated, generateIndent+"go test -race -count=3 -v -run '^TestSingle$' \\") {
		t.Fatalf("the flags or selector were not carried:\n%s", generated)
	}
	if !strings.Contains(generated, generateIndent+`  ./internal/execution | tee -a "$log"`) {
		t.Fatalf("the package or tee append was not carried:\n%s", generated)
	}
}

// A one-line package-wide run states no selector, so it is not a region.
func TestGenerateRefusesASingleLineWholePackageRun(t *testing.T) {
	body := strings.Join([]string{
		generateIndent + `# BEGIN generated: ci-selection run "TestNone"`,
		generateIndent + `go test -count=1 -v ./internal/security/orgaccess/... | tee "$log"`,
		generateIndent + `# END generated: ci-selection run "TestNone"`,
		"",
	}, "\n")
	selections := []selection{{Pattern: "TestNone", Tests: []string{"TestNone"}}}
	if _, err := Generate(body, selections, nil); err == nil {
		t.Fatal("a package-wide run was migrated as a region")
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
// for: every marked region in a committed workflow must equal what the committed
// catalog generates, so a hand edit inside a region fails instead of drifting
// silently. The catalog is the input here, not a projection rebuilt from the
// workflows (#8515 PR3).
func TestCommittedWorkflowsMatchTheGeneratedSelections(t *testing.T) {
	root := filepath.Join("..", "..")
	committed, err := unmarshaledCatalog(filepath.Join("testdata", "ci-selection-catalog.json"))
	if err != nil {
		t.Fatalf("read the committed catalog: %v", err)
	}
	byWorkflow := map[string][]selection{}
	marked := map[string]bool{}
	for _, part := range committed.Selections {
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
		generated, genErr := Generate(body, byWorkflow[workflow], committed.RequiredByWorkflow[workflow])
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

// requiredFixture is a workflow body whose required list is stale: the catalog
// is the source, so Generate must replace the names with the catalog's list.
func requiredFixture() string {
	return strings.Join([]string{
		"      - name: suites",
		"        shell: bash",
		"        run: |",
		generateIndent + "# BEGIN generated: ci-selection required",
		generateIndent + "required=(",
		generateIndent + "  'TestStaleName'",
		generateIndent + "  'TestZeta'",
		generateIndent + ")",
		generateIndent + "# END generated: ci-selection required",
		generateIndent + `for name in "${required[@]}"; do`,
		generateIndent + `  grep -Fq -- "--- PASS: $name" "$log"`,
		generateIndent + "done",
		"",
	}, "\n")
}

// TestGenerateEmitsTheRequiredListFromTheCatalog pins that the required block is
// generated from the catalog, sorted, one name per line.
func TestGenerateEmitsTheRequiredListFromTheCatalog(t *testing.T) {
	generated, err := Generate(requiredFixture(), nil, []string{"TestBeta", "TestAlpha"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if strings.Contains(generated, "TestStaleName") {
		t.Fatalf("a stale required name survived generation:\n%s", generated)
	}
	want := strings.Join([]string{
		generateIndent + "required=(",
		generateIndent + "  'TestAlpha'",
		generateIndent + "  'TestBeta'",
		generateIndent + ")",
	}, "\n")
	if !strings.Contains(generated, want) {
		t.Fatalf("the required block is not the catalog's list sorted:\n%s", generated)
	}
	// The lines that read the list stay hand-written.
	if !strings.Contains(generated, `grep -Fq -- "--- PASS: $name" "$log"`) {
		t.Fatalf("a line outside the required region was changed:\n%s", generated)
	}
}

// TestRequiredGenerationIsIdempotent keeps `-generate` safe to run twice.
func TestRequiredGenerationIsIdempotent(t *testing.T) {
	required := []string{"TestBeta", "TestAlpha"}
	first, err := Generate(requiredFixture(), nil, required)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	again, err := Generate(first, nil, required)
	if err != nil {
		t.Fatalf("generate again: %v", err)
	}
	if first != again {
		t.Fatalf("generating twice changed the text:\nfirst:\n%s\nsecond:\n%s", first, again)
	}
}

// TestRequiredRegionWithoutCatalogNamesIsRefused keeps a region from being
// emptied: demanding nothing by name would make a SKIP look like success.
func TestRequiredRegionWithoutCatalogNamesIsRefused(t *testing.T) {
	if _, err := Generate(requiredFixture(), nil, nil); err == nil {
		t.Fatal("a required region with no catalog names was generated")
	}
}

// TestRequiredRegionMustBeTerminated keeps a malformed workflow from being
// rewritten.
func TestRequiredRegionMustBeTerminated(t *testing.T) {
	broken := strings.Replace(requiredFixture(),
		generateIndent+"# END generated: ci-selection required"+"\n", "", 1)
	if broken == requiredFixture() {
		t.Fatal("the fixture did not change; the negative control is not set up")
	}
	if _, err := Generate(broken, nil, []string{"TestAlpha"}); err == nil {
		t.Fatal("an unterminated required region was accepted")
	}
}

// TestEveryRequiredNameIsSelectedByItsWorkflow keeps the generated list honest:
// a name the workflow demands by name must be selected by one of that
// workflow's `-run` expressions, otherwise the job waits for a test it never
// runs and a SKIP looks like success.
func TestEveryRequiredNameIsSelectedByItsWorkflow(t *testing.T) {
	built := repositoryCatalog(t).catalog
	if len(built.RequiredByWorkflow) == 0 {
		t.Fatal("no workflow carries a required region; the guard would pass without checking anything")
	}
	for workflow, required := range built.RequiredByWorkflow {
		selected := map[string]bool{}
		for _, part := range built.Selections {
			if part.Workflow != workflow {
				continue
			}
			for _, name := range part.Tests {
				selected[name] = true
			}
		}
		for _, name := range required {
			if selected[name] {
				continue
			}
			// A required name may be a subtest (`TestX/case`): the `-run`
			// expression selects the parent test, so the top-level part is what
			// must be selected.
			top := name
			if slash := strings.Index(top, "/"); slash >= 0 {
				top = top[:slash]
			}
			if !selected[top] {
				t.Fatalf("%s demands %s by name but none of its -run expressions selects %s", workflow, name, top)
			}
		}
	}
}
