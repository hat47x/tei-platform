package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Tests for the catalog-as-input direction (#8515 PR3): the catalog is the
// single place a test name is written, so generation reads it, refuses names the
// repository does not declare, and never writes it back.

func TestValidateCatalogRejectsATestNameTheRepositoryDoesNotDeclare(t *testing.T) {
	index := map[string]map[string]bool{"TestAlpha": {"cmd/tei": true}}
	for _, tc := range []struct {
		name string
		cat  catalog
	}{
		{
			name: "missing name",
			cat: catalog{Selections: []selection{{
				Workflow: "w.yml", Pattern: "^TestAlpha$", Tests: []string{"TestAlpha", "TestGhost"},
			}}},
		},
		{
			name: "wrong package",
			cat: catalog{Selections: []selection{{
				Workflow: "w.yml", Pattern: "^TestAlpha$", Tests: []string{"TestAlpha"}, Package: "internal/other",
			}}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateCatalog(tc.cat, index); err == nil {
				t.Fatalf("validateCatalog accepted %+v", tc.cat.Selections)
			}
		})
	}
}

func TestValidateCatalogAcceptsTheDeclaredNameAndPackage(t *testing.T) {
	index := map[string]map[string]bool{"TestAlpha": {"cmd/tei": true}}
	cat := catalog{Selections: []selection{{
		Workflow: "w.yml", Pattern: "^TestAlpha$", Tests: []string{"TestAlpha"}, Package: "cmd/tei",
	}}}
	if err := validateCatalog(cat, index); err != nil {
		t.Fatalf("validateCatalog: %v", err)
	}
}

// TestGenerateUsesTheCatalogAsTheOnlyNameSource is the acceptance case: removing
// a name from the catalog removes it from the expression the workflow gets, and
// nothing else changes.
func TestGenerateUsesTheCatalogAsTheOnlyNameSource(t *testing.T) {
	selections := []selection{{
		Workflow: "tei-postgres-unrun-suites-ci.yml",
		Pattern:  "TestB|TestA",
		// The test list lost TestB; generation must follow the list, not the
		// pattern the workflow still carries.
		Tests:   []string{"TestA", "TestC"},
		Package: "cmd/tei",
	}}
	generated, err := Generate(generateFixture(), selections, nil)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	want := "^TestA$|^TestC$"
	if !strings.Contains(generated, "-run '"+want+`'`) {
		t.Fatalf("the removed name is still in the expression, or the order changed:\n%s", generated)
	}
	if strings.Contains(generated, "TestB") {
		t.Fatalf("the removed name survived generation:\n%s", generated)
	}
	if !strings.Contains(generated, beginPrefix+`"`+want+`"`) {
		t.Fatalf("the marker does not name the generated expression:\n%s", generated)
	}
}

// TestGenerateRefusesARegionTheCatalogDoesNotHold keeps the refuse-a-nobody-can-
// regenerate rule under the reversed direction.
func TestGenerateRefusesARegionTheCatalogDoesNotHold(t *testing.T) {
	selections := []selection{{
		Workflow: "w.yml", Pattern: "^TestOther$", Tests: []string{"TestOther"},
	}}
	if _, err := Generate(generateFixture(), selections, nil); err == nil {
		t.Fatal("generator accepted a marked region the catalog does not hold")
	}
}

// TestCommittedCatalogStatesThePackageOfEveryGeneratedRegion pins the schema
// half: the catalog entry that a marked region is generated from carries the
// region's package, and the package agrees with where the selected tests are
// declared.
func TestCommittedCatalogStatesThePackageOfEveryGeneratedRegion(t *testing.T) {
	root := filepath.Join("..", "..")
	committed, err := unmarshaledCatalog(filepath.Join("testdata", "ci-selection-catalog.json"))
	if err != nil {
		t.Fatalf("read the committed catalog: %v", err)
	}
	index, err := testIndex(root)
	if err != nil {
		t.Fatalf("test index: %v", err)
	}
	regions := 0
	for _, workflow := range workflowNamesWithRegions(t, root) {
		raw, readErr := os.ReadFile(filepath.Join(root, ".github", "workflows", workflow))
		if readErr != nil {
			t.Fatalf("read %s: %v", workflow, readErr)
		}
		for _, expression := range markedExpressionsIn(string(raw)) {
			regions++
			if !strings.HasPrefix(expression, "^") {
				// The region is still written in the pre-migration expression;
				// generation derives the canonical one from the catalog tests.
				continue
			}
			entry, known := catalogEntryFor(committed, workflow, expression)
			if !known {
				t.Errorf("%s: no catalog entry generates the region %q", workflow, expression)
				continue
			}
			if entry.Package == "" {
				t.Errorf("%s: the catalog entry for %q states no package", workflow, expression)
				continue
			}
			for _, name := range entry.Tests {
				if !packageMatchesRegion(entry.Package, index[name]) {
					t.Errorf("%s: %q is not declared in the stated package %q",
						workflow, name, entry.Package)
				}
			}
		}
	}
	if regions == 0 {
		t.Fatal("no generated region found; the check would pass without reading one")
	}
}

// markedExpressionsIn returns the expressions each BEGIN marker names.
func markedExpressionsIn(body string) []string {
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if pattern, ok := markedPattern(line); ok {
			out = append(out, pattern)
		}
	}
	return out
}

// catalogEntryFor finds the catalog entry that generates a region, accepting
// either the expression the region states today or the canonical expression its
// tests imply.
func catalogEntryFor(cat catalog, workflow, expression string) (selection, bool) {
	for _, part := range cat.Selections {
		if part.Workflow != workflow {
			continue
		}
		if part.Pattern == expression || canonicalExpression(part.Tests) == expression {
			return part, true
		}
	}
	return selection{}, false
}

// TestEveryGeneratedRegionPackageIsInTheWorkflowPaths is the acceptance case the
// plan states as "tests が paths: に含まれる": a change to the package a region
// runs must start the workflow that runs it.
func TestEveryGeneratedRegionPackageIsInTheWorkflowPaths(t *testing.T) {
	root := filepath.Join("..", "..")
	committed, err := unmarshaledCatalog(filepath.Join("testdata", "ci-selection-catalog.json"))
	if err != nil {
		t.Fatalf("read the committed catalog: %v", err)
	}
	checked := 0
	for _, workflow := range workflowNamesWithRegions(t, root) {
		raw, readErr := os.ReadFile(filepath.Join(root, ".github", "workflows", workflow))
		if readErr != nil {
			t.Fatalf("read %s: %v", workflow, readErr)
		}
		filters := workflowPathFilters(string(raw))
		for _, part := range selectionsForWorkflow(committed, workflow) {
			if part.Package == "" {
				continue
			}
			checked++
			// A region may name a subtree (./internal/concern/...); the directory
			// half is what a paths filter has to cover.
			pkgDir := strings.TrimSuffix(part.Package, "/...")
			covered := false
			for _, filter := range filters {
				dir := strings.TrimPrefix(filter, "./")
				dir = strings.TrimSuffix(dir, "/**")
				dir = strings.TrimSuffix(dir, "/")
				dir = strings.TrimSuffix(dir, "*")
				// Either the filter names the package directory (or a wildcard
				// above it: internal/driver/** covers internal/driver/validationread),
				// or it names a file inside the package: a change to the package
				// starts this workflow in both cases.
				if pkgDir == dir ||
					strings.HasPrefix(pkgDir, dir+"/") ||
					strings.HasPrefix(dir, pkgDir+"/") {
					covered = true
					break
				}
			}
			if !covered {
				t.Errorf("%s: the generated region's package %q is not covered by any paths: filter (%v)",
					workflow, part.Package, filters)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no generated region package checked; the guard would pass without reading one")
	}
}

// workflowNamesWithRegions lists the committed workflows that carry a marker.
func workflowNamesWithRegions(t *testing.T, root string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var out []string
	for _, path := range paths {
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read %s: %v", path, readErr)
		}
		if strings.Contains(string(raw), beginPrefix) || strings.Contains(string(raw), requiredBegin) {
			out = append(out, filepath.Base(path))
		}
	}
	sort.Strings(out)
	return out
}

// selectionsForWorkflow returns the committed catalog entries for one workflow.
func selectionsForWorkflow(cat catalog, workflow string) []selection {
	var out []selection
	for _, part := range cat.Selections {
		if part.Workflow == workflow {
			out = append(out, part)
		}
	}
	return out
}

// workflowPathFilters returns the entries under a workflow's `paths:` lists.
func workflowPathFilters(body string) []string {
	lines := strings.Split(body, "\n")
	var out []string
	pathIndent := -1
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " "))
		if strings.HasPrefix(trimmed, "paths:") {
			pathIndent = indent
			continue
		}
		if pathIndent < 0 {
			continue
		}
		if trimmed == "" {
			continue
		}
		if indent <= pathIndent && !strings.HasPrefix(trimmed, "- ") {
			pathIndent = -1
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			value := strings.Trim(strings.TrimSpace(strings.TrimPrefix(trimmed, "- ")), "'\"")
			out = append(out, value)
		}
	}
	return out
}
