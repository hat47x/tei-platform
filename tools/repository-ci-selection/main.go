// Command repository-ci-selection writes what each workflow's `-run` argument
// selects, as one catalog file.
//
// The workflows select tests by regular expression, so "which tests does this
// job run" is not readable from the YAML alone: `-run '^Test(R[1-6]|B[1-3])'`
// names nine tests, and `-run '^TestOrgAxisAsOf(ActualPostgres|…OptIn)$'` composes
// names from fragments. This tool evaluates those expressions against the
// repository's test catalog and writes the expanded selection, so a reviewer
// can read one file instead of re-deriving it, and so the next step (generating
// the `-run` lists from a single source, #8515) has a starting artifact.
//
// It changes nothing: no workflow is edited, and no guard compares the output
// with a committed copy yet. `-check` answers "would a generated catalog match
// the committed one", which is the first half of making the catalog generated.
//
// Usage:
//
//	go run ./tools/repository-ci-selection -catalog-out testdata/ci-selection-catalog.json
//	go run ./tools/repository-ci-selection -print
//	go run ./tools/repository-ci-selection -check
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const schema = "tei.ci-selection-catalog/v0"

// testFuncStartRe finds a top-level test declaration anywhere in a file.
var testFuncStartRe = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

// runPatternRe captures the argument of a `-run` flag inside a workflow.
var runPatternRe = regexp.MustCompile(`-run '([^']*)'`)

// packageTargetRe finds the package a `go test` line names.
var packageTargetRe = regexp.MustCompile(`\./((?:[A-Za-z0-9_.\-]|\*|/)+)`)

// selection is one `-run` argument and the tests it selects.
type selection struct {
	Workflow string   `json:"workflow"`
	Pattern  string   `json:"pattern"`
	Tests    []string `json:"tests"`
}

// catalog is the file this tool writes.
//
// It holds the selections only. A repository-wide test count used to sit here,
// and it made the artifact stale whenever anyone added a test anywhere, even
// when no `-run` argument changed. The count is still printed by -print, but it
// is not part of the contract the artifact records.
type catalog struct {
	Schema     string      `json:"schema"`
	Selections []selection `json:"selections"`
	// RequiredByWorkflow holds the test names a workflow demands by name, keyed
	// by workflow file. It is the single place those names are written: the
	// workflow's `required=(` block is generated from here (#8515).
	RequiredByWorkflow map[string][]string `json:"requiredByWorkflow,omitempty"`
}

// testNames returns every top-level test name in the module.
func testNames(root string) (map[string]bool, error) {
	names := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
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
		for _, match := range testFuncStartRe.FindAllStringSubmatch(string(text), -1) {
			names[match[1]] = true
		}
		return nil
	})
	return names, err
}

// selections returns every `-run` argument in the workflows with the tests it
// selects. A pattern that compiles but selects nothing is kept with an empty
// list: that is the case a reader most needs to see.
func selections(root string, names map[string]bool) ([]selection, error) {
	paths, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no workflows found under %s", root)
	}
	out := []selection{}
	for _, path := range paths {
		text, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		body := string(text)
		workflow := filepath.Base(path)
		for _, match := range runPatternRe.FindAllStringSubmatch(body, -1) {
			pattern := match[1]
			compiled, compileErr := regexp.Compile(pattern)
			if compileErr != nil {
				// `go test` would refuse the same argument; record the pattern
				// without tests so the catalog still shows it.
				out = append(out, selection{Workflow: workflow, Pattern: pattern, Tests: []string{}})
				continue
			}
			selected := []string{}
			for name := range names {
				if compiled.MatchString(name) {
					selected = append(selected, name)
				}
			}
			sort.Strings(selected)
			out = append(out, selection{Workflow: workflow, Pattern: pattern, Tests: selected})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Workflow != out[j].Workflow {
			return out[i].Workflow < out[j].Workflow
		}
		return out[i].Pattern < out[j].Pattern
	})
	return out, nil
}

// build assembles the catalog for a module root.
func build(root string) (catalog, int, error) {
	names, err := testNames(root)
	if err != nil {
		return catalog{}, 0, err
	}
	if len(names) == 0 {
		return catalog{}, 0, fmt.Errorf("no test names found under %s", root)
	}
	parts, err := selections(root, names)
	if err != nil {
		return catalog{}, 0, err
	}
	if len(parts) == 0 {
		return catalog{}, 0, fmt.Errorf("no -run argument found under %s", root)
	}
	required, reqErr := requiredRegions(root)
	if reqErr != nil {
		return catalog{}, 0, reqErr
	}
	return catalog{Schema: schema, Selections: parts, RequiredByWorkflow: required}, len(names), nil
}

// unmarshaledCatalog reads a catalog file.
func unmarshaledCatalog(path string) (catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return catalog{}, err
	}
	var out catalog
	if err := json.Unmarshal(raw, &out); err != nil {
		return catalog{}, err
	}
	return out, nil
}

func main() {
	catalogOut := flag.String("catalog-out", "", "write the catalog here instead of overwriting anything")
	printSummary := flag.Bool("print", false, "print a summary of the selections")
	check := flag.Bool("check", false, "compare a freshly built catalog with the committed one at -catalog-out")
	generate := flag.Bool("generate", false, "rewrite the marked -run regions of every workflow from the catalog, then rewrite the catalog")
	root := flag.String("root", ".", "module root to read")
	flag.Parse()

	built, testCount, err := build(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", err)
		os.Exit(1)
	}

	switch {
	case *generate:
		// Generation changes the `-run` expressions, so the catalog is rebuilt
		// from the generated workflows and written afterwards: one pass leaves
		// both the workflows and the catalog at a fixed point.
		if *catalogOut == "" {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: -generate needs -catalog-out\n")
			os.Exit(2)
		}
		written, genErr := generateWorkflows(*root, built)
		if genErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", genErr)
			os.Exit(1)
		}
		regenerated, _, buildErr := build(*root)
		if buildErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", buildErr)
			os.Exit(1)
		}
		raw, marshalErr := json.MarshalIndent(regenerated, "", "  ")
		if marshalErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", marshalErr)
			os.Exit(1)
		}
		if writeErr := os.WriteFile(*catalogOut, append(raw, '\n'), 0o644); writeErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", writeErr)
			os.Exit(1)
		}
		fmt.Printf("generated %d workflow(s); wrote %s (%d selections)\n", len(written), *catalogOut, len(regenerated.Selections))
	case *check:
		if *catalogOut == "" {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: -check needs -catalog-out\n")
			os.Exit(2)
		}
		committed, readErr := unmarshaledCatalog(*catalogOut)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", readErr)
			os.Exit(1)
		}
		if comparableJSON(built) != comparableJSON(committed) {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %s is stale; run -catalog-out to regenerate\n", *catalogOut)
			os.Exit(1)
		}
		fmt.Printf("catalog matches %s (%d selections)\n", *catalogOut, len(built.Selections))
	case *catalogOut != "":
		raw, marshalErr := json.MarshalIndent(built, "", "  ")
		if marshalErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", marshalErr)
			os.Exit(1)
		}
		if writeErr := os.WriteFile(*catalogOut, append(raw, '\n'), 0o644); writeErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", writeErr)
			os.Exit(1)
		}
		fmt.Printf("wrote %s (%d selections, %d tests in the repo)\n", *catalogOut, len(built.Selections), testCount)
	case *printSummary:
		printCatalogSummary(built, testCount)
	default:
		printCatalogSummary(built, testCount)
	}
}

// printCatalogSummary prints the shapes a reader asks about: how many
// selections name nothing, and how many tests are reached by at least one.
func printCatalogSummary(built catalog, testCount int) {
	unmatched := 0
	reachedTests := map[string]bool{}
	for _, part := range built.Selections {
		if len(part.Tests) == 0 {
			unmatched++
		}
		for _, name := range part.Tests {
			reachedTests[name] = true
		}
	}
	fmt.Printf("tests: %d\n", testCount)
	fmt.Printf("selections: %d\n", len(built.Selections))
	fmt.Printf("selections that name no test: %d\n", unmatched)
	fmt.Printf("tests named by at least one selection: %d\n", len(reachedTests))
	fmt.Printf("tests named by no selection: %d\n", testCount-len(reachedTests))
	for _, part := range built.Selections {
		if len(part.Tests) == 0 {
			fmt.Printf("  names no test: %s %q\n", part.Workflow, part.Pattern)
		}
	}
}

// comparableJSON renders a catalog deterministically for comparison.
func comparableJSON(built catalog) string {
	raw, err := json.MarshalIndent(built, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}
