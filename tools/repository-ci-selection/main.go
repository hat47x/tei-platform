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

// selection is one `-run` argument and the tests it selects. Package is set
// for selections that a generated region owns: a region is keyed by its
// expression and occurrence, and its package is part of what the catalog states
// per region (#8515 PR3).
type selection struct {
	Workflow string   `json:"workflow"`
	Pattern  string   `json:"pattern"`
	Tests    []string `json:"tests"`
	Package  string   `json:"package,omitempty"`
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

// testIndex returns every top-level test name in the module, mapped to the set
// of package directories that declare it. A test name can be declared in more
// than one package (lifecyclepg and lifecyclesqlite both declare
// TestTwoProcessesCannotBothDispatch), so a single package would silently
// mis-attribute the name; the set keeps both.
func testIndex(root string) (map[string]map[string]bool, error) {
	index := map[string]map[string]bool{}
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
		pkg, relErr := filepath.Rel(root, filepath.Dir(path))
		if relErr != nil {
			return relErr
		}
		pkg = filepath.ToSlash(pkg)
		for _, match := range testFuncStartRe.FindAllStringSubmatch(string(text), -1) {
			if index[match[1]] == nil {
				index[match[1]] = map[string]bool{}
			}
			index[match[1]][pkg] = true
		}
		return nil
	})
	return index, err
}

// selections returns every `-run` argument in the workflows with the tests it
// selects. A pattern that compiles but selects nothing is kept with an empty
// list: that is the case a reader most needs to see.
// stripCommentLines removes full-line comments from a workflow body before it is
// scanned for -run selections. A commented-out command is prose, not a selection.
// Generated markers stay: they are comments by syntax but carry the region
// identity the scan reads.
func stripCommentLines(body string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") &&
			!strings.HasPrefix(trimmed, "# BEGIN generated: ci-selection") &&
			!strings.HasPrefix(trimmed, "# END generated: ci-selection") {
			out = append(out, "")
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func selections(root string, names map[string]map[string]bool) ([]selection, error) {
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
		body := stripCommentLines(string(text))
		workflow := filepath.Base(path)
		regionPackages := generatedRegionPackages(body)
		for _, match := range runPatternRe.FindAllStringSubmatch(body, -1) {
			pattern := match[1]
			compiled, compileErr := regexp.Compile(pattern)
			if compileErr != nil {
				// `go test` would refuse the same argument; record the pattern
				// without tests so the catalog still shows it.
				out = append(out, selection{Workflow: workflow, Pattern: pattern, Tests: []string{}})
				continue
			}
			regionPackage := regionPackages[pattern]
			selected := []string{}
			for name := range names {
				if !compiled.MatchString(name) {
					continue
				}
				// A generated region runs exactly one package. A repo-wide name
				// expansion would attribute a same-named test declared in another
				// package to this region, so the region's entry only takes tests
				// that package declares: the catalog's tests are the set the
				// command actually executes.
				if !packageMatchesRegion(regionPackage, names[name]) {
					continue
				}
				selected = append(selected, name)
			}
			sort.Strings(selected)
			out = append(out, selection{
				Workflow: workflow,
				Pattern:  pattern,
				Tests:    selected,
				// A generated region states its package in its command; that is
				// the package half of the region's catalog entry (#8515 PR3).
				Package: regionPackages[pattern],
			})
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
	index, err := testIndex(root)
	if err != nil {
		return catalog{}, 0, err
	}
	if len(index) == 0 {
		return catalog{}, 0, fmt.Errorf("no test names found under %s", root)
	}
	parts, err := selections(root, index)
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
	return catalog{Schema: schema, Selections: parts, RequiredByWorkflow: required}, len(index), nil
}

// packageMatchesRegion reports whether a package set belongs to the package
// expression a generated region states. A region may name a subtree
// (./internal/concern/...), in which case packages under that directory match;
// otherwise the package must be declared exactly.
func packageMatchesRegion(packageExpr string, pkgs map[string]bool) bool {
	if packageExpr == "" {
		return true
	}
	if strings.HasSuffix(packageExpr, "/...") {
		prefix := strings.TrimSuffix(packageExpr, "/...")
		for pkg := range pkgs {
			if pkg == prefix || strings.HasPrefix(pkg, prefix+"/") {
				return true
			}
		}
		return false
	}
	return pkgs[packageExpr]
}

// validateCatalog checks the half of the contract that does not need a
// workflow: every test name a catalog selection lists must exist in the
// repository, and when a selection states a package the test must be declared
// in that package. A name that does not exist is exactly the drift the catalog
// is supposed to prevent, so generation refuses it instead of emitting an
// expression that can never match.
func validateCatalog(cat catalog, index map[string]map[string]bool) error {
	for _, part := range cat.Selections {
		for _, name := range part.Tests {
			pkgs, known := index[name]
			if !known || len(pkgs) == 0 {
				return fmt.Errorf("%s: selection %q lists %q, which is not a test in the repository",
					part.Workflow, part.Pattern, name)
			}
			if !packageMatchesRegion(part.Package, pkgs) {
				return fmt.Errorf("%s: selection %q states package %q but %q is not declared there",
					part.Workflow, part.Pattern, part.Package, name)
			}
		}
	}
	return nil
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
	catalogPath := flag.String("catalog-out", "", "catalog file: read as the source with -generate/-check, written with -catalog-out")
	printSummary := flag.Bool("print", false, "print a summary of the selections")
	check := flag.Bool("check", false, "check that the committed workflows match the generation from the catalog at -catalog-out")
	generate := flag.Bool("generate", false, "rewrite the marked regions from the catalog at -catalog-out; the catalog is not rewritten")
	root := flag.String("root", ".", "module root to read")
	flag.Parse()

	if *generate || *check {
		if *catalogPath == "" {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: -generate and -check need -catalog-out naming the catalog to read\n")
			os.Exit(2)
		}
		index, indexErr := testIndex(*root)
		if indexErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", indexErr)
			os.Exit(1)
		}
		committed, readErr := unmarshaledCatalog(*catalogPath)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", readErr)
			os.Exit(1)
		}
		if validateErr := validateCatalog(committed, index); validateErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", validateErr)
			os.Exit(1)
		}
		if *generate {
			// The catalog is the input here. Generation never writes it: a name
			// is edited in one place, and the workflows follow (#8515 PR3).
			changed, genErr := generateWorkflows(*root, committed)
			if genErr != nil {
				fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", genErr)
				os.Exit(1)
			}
			fmt.Printf("generated %d workflow(s) from %s (%d selections); the catalog was not rewritten\n",
				len(changed), *catalogPath, len(committed.Selections))
			return
		}
		mismatched, chkErr := checkWorkflows(*root, committed)
		if chkErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", chkErr)
			os.Exit(1)
		}
		if len(mismatched) > 0 {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %s does not generate these workflows:\n", *catalogPath)
			for _, workflow := range mismatched {
				fmt.Fprintf(os.Stderr, "  %s\n", workflow)
			}
			os.Exit(1)
		}
		fmt.Printf("workflows match the generation from %s (%d selections)\n", *catalogPath, len(committed.Selections))
		return
	}

	built, testCount, err := build(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", err)
		os.Exit(1)
	}

	switch {
	case *catalogPath != "":
		// Writing the catalog is the explicit refresh (migration) step: it
		// records what the workflows select today, including each generated
		// region's package, so the catalog can be used as the source next.
		raw, marshalErr := json.MarshalIndent(built, "", "  ")
		if marshalErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", marshalErr)
			os.Exit(1)
		}
		if writeErr := os.WriteFile(*catalogPath, append(raw, '\n'), 0o644); writeErr != nil {
			fmt.Fprintf(os.Stderr, "repository-ci-selection: %v\n", writeErr)
			os.Exit(1)
		}
		fmt.Printf("wrote %s (%d selections, %d tests in the repo)\n", *catalogPath, len(built.Selections), testCount)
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
