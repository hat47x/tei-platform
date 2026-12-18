package ael

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strings"
)

// CheckKind is the wire identifier of the check report.
const CheckKind = "tei.ael.check/v0"

// Finding severities. A warning is reported and does not fail the check; an
// error makes the repository disagree with a dependency, a constraint or a
// verification condition.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Finding is one disagreement between the declaration and the repository.
type Finding struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"`
	Rule      string `json:"rule,omitempty"`
	Component string `json:"component,omitempty"`
	Package   string `json:"package,omitempty"`
	File      string `json:"file,omitempty"`
	Line      int    `json:"line,omitempty"`
	Message   string `json:"message"`
}

// DeclarationRef names the declaration a report was produced from.
type DeclarationRef struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
	Name   string `json:"name"`
}

// Summary counts what the check read and what it found.
type Summary struct {
	Packages   int `json:"packages"`
	Components int `json:"components"`
	Rules      int `json:"rules"`
	Findings   int `json:"findings"`
	Errors     int `json:"errors"`
	Warnings   int `json:"warnings"`
}

// Report is the answer of one check.
type Report struct {
	Kind string `json:"kind"`
	Root string `json:"root"`
	// Module is the Go module the scan read from the checked repository's
	// go.mod. It is reported because a clean result is only meaningful for the
	// module that was actually read: the checker no longer refuses a
	// repository by name, so the report has to say which repository it judged.
	Module      string         `json:"module"`
	Declaration DeclarationRef `json:"declaration"`
	Summary     Summary        `json:"summary"`
	Scope       ScanScope      `json:"scope"`
	Status      string         `json:"status"`
	Findings    []Finding      `json:"findings"`
}

// Check compares the declaration with the scanned repository.
func Check(doc *Document, declarationPath, declarationDigest string, graph *Graph) Report {
	report := Report{
		Kind:   CheckKind,
		Root:   graph.Root,
		Module: graph.Module,
		Declaration: DeclarationRef{
			Path:   declarationPath,
			Digest: declarationDigest,
			Name:   doc.Name,
		},
		Summary: Summary{
			Packages:   len(graph.Packages),
			Components: len(doc.Components),
			Rules:      len(doc.Conventions) + len(doc.Constraints) + len(doc.Verifications),
		},
		Scope:    graph.Scope,
		Findings: []Finding{},
	}

	matches := assignComponents(doc.Components, graph)

	report.Findings = append(report.Findings, checkCoverage(doc.Components, graph, matches)...)
	// A nested module the declaration owns but does not read is the case where
	// "clean" would speak for a tree the scan never looked at. Report it next to
	// coverage, before the rules that only see read packages.
	report.Findings = append(report.Findings, checkUnreadClaimedTrees(doc, graph)...)
	report.Findings = append(report.Findings, checkDependencies(doc, graph, matches)...)
	report.Findings = append(report.Findings, checkConstraints(doc, graph, matches)...)
	report.Findings = append(report.Findings, checkConventions(doc, graph, matches)...)
	report.Findings = append(report.Findings, checkVerifications(doc, graph)...)

	sortFindings(report.Findings)
	for _, finding := range report.Findings {
		switch finding.Severity {
		case SeverityError:
			report.Summary.Errors++
		case SeverityWarning:
			report.Summary.Warnings++
		}
	}
	report.Summary.Findings = len(report.Findings)
	switch {
	case report.Summary.Errors > 0:
		report.Status = "violations"
	case report.Summary.Warnings > 0:
		report.Status = "warnings"
	default:
		report.Status = "clean"
	}
	return report
}

// assignComponents maps every package directory to the components that own it,
// and every component to the packages it owns. A package belongs to every
// component whose prefix contains it; the caller reports overlaps rather than
// picking one silently.
func assignComponents(declared []Component, graph *Graph) map[string][]string {
	matches := map[string][]string{}
	for _, pkg := range graph.Packages {
		for _, component := range declared {
			if componentOwnsDirectory(component, pkg.Dir) {
				matches[pkg.Dir] = append(matches[pkg.Dir], component.ID)
			}
		}
	}
	return matches
}

// componentOwnsDirectory reports whether the component's paths contain the
// directory and none of its excludes do. A broad component can therefore leave
// a separable sub-tree to a component that names it directly.
func componentOwnsDirectory(component Component, dir string) bool {
	within := false
	for _, declaredPath := range component.Paths {
		if directoryWithin(dir, declaredPath) {
			within = true
			break
		}
	}
	if !within {
		return false
	}
	for _, excludedPath := range component.Exclude {
		if directoryWithin(dir, excludedPath) {
			return false
		}
	}
	return true
}

// directoryWithin reports whether dir is the declared path or sits below it.
func directoryWithin(dir, declared string) bool {
	declared = strings.TrimSuffix(path.Clean(strings.ReplaceAll(declared, "\\", "/")), "/")
	if declared == "." {
		return true
	}
	return dir == declared || strings.HasPrefix(dir, declared+"/")
}

// checkUnreadClaimedTrees reports a separate Go module that sits inside a
// component's path without being declared in nestedModules. The declaration
// claims the tree, the scan skips it as another build unit, and a clean result
// would otherwise be read as covering it. It is a warning because the fix is a
// declaration decision: opt the tree in, or exclude it from the component.
// A skipped nested module outside every component path is not reported here; no
// component claims it, and AEL_PACKAGE_NOT_IN_COMPONENT already covers the
// packages it would contain if it were read.
func checkUnreadClaimedTrees(doc *Document, graph *Graph) []Finding {
	findings := []Finding{}
	for _, dir := range graph.Scope.NestedModules {
		for _, component := range doc.Components {
			if !componentOwnsDirectory(component, dir) {
				continue
			}
			findings = append(findings, Finding{
				Code:      "AEL_NESTED_MODULE_NOT_SCANNED",
				Severity:  SeverityWarning,
				Rule:      "scope",
				Component: component.ID,
				File:      dir,
				Message: fmt.Sprintf(
					"%s is a separate Go module inside component %q's path; the declaration does not read it (add it to nestedModules, or exclude the tree from the component)",
					dir, component.ID),
			})
			break
		}
	}
	return findings
}

func checkCoverage(declared []Component, graph *Graph, matches map[string][]string) []Finding {
	var findings []Finding
	for _, pkg := range graph.Packages {
		switch len(matches[pkg.Dir]) {
		case 0:
			findings = append(findings, Finding{
				Code:     "AEL_PACKAGE_NOT_IN_COMPONENT",
				Severity: SeverityError,
				Rule:     "components",
				Package:  pkg.ImportPath,
				File:     pkg.Dir,
				Message:  fmt.Sprintf("package %s is not owned by any declared component", pkg.ImportPath),
			})
		case 1:
		default:
			findings = append(findings, Finding{
				Code:     "AEL_COMPONENT_OVERLAP",
				Severity: SeverityError,
				Rule:     "components",
				Package:  pkg.ImportPath,
				File:     pkg.Dir,
				Message:  fmt.Sprintf("package %s is claimed by more than one component: %s", pkg.ImportPath, strings.Join(matches[pkg.Dir], ", ")),
			})
		}
	}
	for _, component := range declared {
		empty := true
		for _, pkg := range graph.Packages {
			if len(matches[pkg.Dir]) == 1 && matches[pkg.Dir][0] == component.ID {
				empty = false
				break
			}
		}
		if empty {
			findings = append(findings, Finding{
				Code:      "AEL_COMPONENT_EMPTY",
				Severity:  SeverityWarning,
				Rule:      "components",
				Component: component.ID,
				Message:   fmt.Sprintf("component %s owns no scanned package; its paths %s match nothing", component.ID, strings.Join(component.Paths, ", ")),
			})
		}
	}
	return findings
}

func checkDependencies(doc *Document, graph *Graph, matches map[string][]string) []Finding {
	layers := map[string]Layer{}
	for _, layer := range doc.Dependencies.Layers {
		layers[layer.ID] = layer
	}
	componentByID := map[string]Component{}
	for _, component := range doc.Components {
		componentByID[component.ID] = component
	}
	allowedEdges := map[string]bool{}
	for _, edge := range doc.Dependencies.AllowedEdges {
		allowedEdges[edge.From+"\x00"+edge.To] = true
	}
	forbiddenModules := map[string]bool{}
	for _, module := range doc.Dependencies.Modules.Forbid {
		forbiddenModules[module] = true
	}

	var findings []Finding
	for _, pkg := range graph.Packages {
		if len(matches[pkg.Dir]) != 1 {
			continue
		}
		from := matches[pkg.Dir][0]
		fromLayer := componentByID[from].Layer
		for _, file := range pkg.Files {
			for _, imported := range file.Imports {
				switch {
				case graph.isInternalImport(imported.Path):
					target := graph.ByImportPath[imported.Path]
					if target == nil {
						// The import names a directory this check does not scan
						// (an excluded testdata tree, for example). The
						// declaration said that tree is not part of the
						// architecture, so it is not a dependency finding.
						continue
					}
					if len(matches[target.Dir]) != 1 {
						continue
					}
					to := matches[target.Dir][0]
					if from == to {
						continue
					}
					if allowedEdges[from+"\x00"+to] {
						continue
					}
					allowedByLayer := false
					for _, dependent := range layers[fromLayer].MayDependOn {
						if dependent == componentByID[to].Layer {
							allowedByLayer = true
							break
						}
					}
					if allowedByLayer {
						continue
					}
					findings = append(findings, Finding{
						Code:      "AEL_FORBIDDEN_DEPENDENCY",
						Severity:  SeverityError,
						Rule:      "dependencies.layers",
						Component: from,
						Package:   pkg.ImportPath,
						File:      file.Path,
						Line:      imported.Line,
						Message: fmt.Sprintf("%s (%s) imports %s (%s), which layer %s does not allow",
							from, fromLayer, to, componentByID[to].Layer, fromLayer),
					})
				case graph.isStandardLibrary(imported.Path):
					// Standard-library imports are the constraint section's
					// business, not the module policy's.
				default:
					module := graph.moduleFor(pkg, imported.Path)
					if module == "" {
						findings = append(findings, Finding{
							Code:      "AEL_UNDECLARED_MODULE",
							Severity:  SeverityError,
							Rule:      "dependencies.modules",
							Component: from,
							Package:   pkg.ImportPath,
							File:      file.Path,
							Line:      imported.Line,
							Message:   fmt.Sprintf("import %q names a module go.mod does not declare", imported.Path),
						})
						continue
					}
					if forbiddenModules[module] {
						findings = append(findings, Finding{
							Code:      "AEL_FORBIDDEN_MODULE",
							Severity:  SeverityError,
							Rule:      "dependencies.modules",
							Component: from,
							Package:   pkg.ImportPath,
							File:      file.Path,
							Line:      imported.Line,
							Message:   fmt.Sprintf("%s imports forbidden module %q", from, module),
						})
					}
				}
			}
		}
	}
	return findings
}

func checkConstraints(doc *Document, graph *Graph, matches map[string][]string) []Finding {
	var findings []Finding
	for _, constraint := range doc.Constraints {
		severity := constraint.SeverityOrDefault()
		for _, pkg := range scopedPackages(doc, graph, matches, constraint.Scope) {
			if pkg.Command && !constraint.IncludeMainPackages {
				continue
			}
			for _, file := range pkg.Files {
				if file.Generated && !constraint.IncludeGenerated {
					continue
				}
				if strings.HasSuffix(file.Name, "_test.go") && !constraint.includesTests() {
					continue
				}
				switch constraint.Kind {
				case "forbidden-import":
					for _, imported := range file.Imports {
						if constraint.matchesImport(imported.Path) {
							findings = append(findings, Finding{
								Code:     "AEL_FORBIDDEN_IMPORT",
								Severity: severity,
								Rule:     constraint.ID,
								Package:  pkg.ImportPath,
								File:     file.Path,
								Line:     imported.Line,
								Message:  fmt.Sprintf("import %q is forbidden by %s", imported.Path, constraint.ID),
							})
						}
					}
				case "forbidden-symbol":
					for _, use := range symbolUses(file, constraint.Symbol) {
						findings = append(findings, Finding{
							Code:     "AEL_FORBIDDEN_SYMBOL",
							Severity: severity,
							Rule:     constraint.ID,
							Package:  pkg.ImportPath,
							File:     file.Path,
							Line:     use.line,
							Message:  fmt.Sprintf("%s uses %s, which %s forbids", file.Path, constraint.Symbol, constraint.ID),
						})
					}
				}
			}
		}
	}
	return findings
}

func (c Constraint) matchesImport(imported string) bool {
	if c.ImportPrefix {
		return imported == c.Import || strings.HasPrefix(imported, c.Import+"/")
	}
	return imported == c.Import
}

// includesTests reports whether the constraint applies to *_test.go files.
// The default is kind-dependent: an import constraint is about the library a
// consumer compiles, so it also reads the tests' imports (a test still
// compiles), while a symbol constraint is about a decision the authoring code
// makes, so tests decide nothing.
func (c Constraint) includesTests() bool {
	if c.IncludeTests == nil {
		return c.Kind == "forbidden-import"
	}
	return *c.IncludeTests
}

// SeverityOrDefault keeps constraints that do not name a severity at the
// enforceable default. A constraint that needs to document known debt can say
// "warning" instead of silently passing.
func (c Constraint) SeverityOrDefault() string {
	if c.Severity == "" {
		return SeverityError
	}
	return c.Severity
}

func checkConventions(doc *Document, graph *Graph, matches map[string][]string) []Finding {
	var findings []Finding
	for _, convention := range doc.Conventions {
		for _, pkg := range scopedPackages(doc, graph, matches, convention.Scope) {
			// The component is carried on the convention findings so a reader
			// can filter them: a package that opens the JSON report needs to
			// know which component the rule was scoped to without re-deriving it.
			component := ""
			if owners := matches[pkg.Dir]; len(owners) == 1 {
				component = owners[0]
			}
			switch convention.Kind {
			case "file-naming":
				includeTests := convention.IncludeTests == nil || *convention.IncludeTests
				for _, file := range pkg.Files {
					if !includeTests && strings.HasSuffix(file.Name, "_test.go") {
						continue
					}
					if matched, _ := path.Match(convention.Pattern, file.Name); matched {
						continue
					}
					findings = append(findings, Finding{
						Code:      "AEL_FILE_NAME_MISMATCH",
						Severity:  SeverityWarning,
						Rule:      convention.ID,
						Component: component,
						Package:   pkg.ImportPath,
						File:      file.Path,
						Message:   fmt.Sprintf("%s does not match %s; %s", file.Name, convention.Pattern, convention.ID),
					})
				}
			case "package-documentation":
				if pkg.HasPackageDoc {
					continue
				}
				findings = append(findings, Finding{
					Code:      "AEL_PACKAGE_DOC_MISSING",
					Severity:  SeverityWarning,
					Rule:      convention.ID,
					Component: component,
					Package:   pkg.ImportPath,
					File:      pkg.Dir,
					Message:   fmt.Sprintf("package %s has no package comment in any non-test file", pkg.ImportPath),
				})
			case "test-file-presence":
				if packageHasTestFile(pkg) {
					continue
				}
				findings = append(findings, Finding{
					Code:      "AEL_TEST_FILE_MISSING",
					Severity:  SeverityWarning,
					Rule:      convention.ID,
					Component: component,
					Package:   pkg.ImportPath,
					File:      pkg.Dir,
					Message:   fmt.Sprintf("package %s has no test file", pkg.ImportPath),
				})
			}
		}
	}
	return findings
}

func checkVerifications(doc *Document, graph *Graph) []Finding {
	var findings []Finding
	for _, verification := range doc.Verifications {
		if verification.Kind != "test-presence" {
			continue
		}
		pkg := graph.ByImportPath[verification.Package]
		if pkg == nil {
			findings = append(findings, Finding{
				Code:     "AEL_VERIFICATION_PACKAGE_MISSING",
				Severity: SeverityError,
				Rule:     verification.ID,
				Package:  verification.Package,
				Message:  fmt.Sprintf("verification %s names package %s, which the scan did not find", verification.ID, verification.Package),
			})
			continue
		}
		found := false
		for _, name := range pkg.TestFunctions {
			if name == verification.Test {
				found = true
				break
			}
		}
		if !found {
			findings = append(findings, Finding{
				Code:     "AEL_VERIFICATION_TEST_MISSING",
				Severity: SeverityError,
				Rule:     verification.ID,
				Package:  verification.Package,
				File:     pkg.Dir,
				Message:  fmt.Sprintf("verification %s names test %s, which package %s does not declare", verification.ID, verification.Test, verification.Package),
			})
		}
	}
	return findings
}

func scopedPackages(doc *Document, graph *Graph, matches map[string][]string, scope Scope) []*Package {
	inScope := map[string]bool{}
	for _, id := range scope.Components {
		inScope[id] = true
	}
	var selected []*Package
	for _, pkg := range graph.Packages {
		if len(matches[pkg.Dir]) != 1 {
			continue
		}
		if len(inScope) > 0 && !inScope[matches[pkg.Dir][0]] {
			continue
		}
		selected = append(selected, pkg)
	}
	return selected
}

type symbolUse struct {
	line int
}

func symbolUses(file PackageFile, symbol string) []symbolUse {
	parts := strings.Split(symbol, ".")
	if len(parts) != 2 {
		return nil
	}
	fileSet := token.NewFileSet()
	parsed, err := parser.ParseFile(fileSet, file.Absolute, nil, 0)
	if err != nil {
		return nil
	}
	var uses []symbolUse
	ast.Inspect(parsed, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		identifier, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		if identifier.Name == parts[0] && selector.Sel.Name == parts[1] {
			uses = append(uses, symbolUse{line: fileSet.Position(selector.Pos()).Line})
		}
		return true
	})
	return uses
}

// isInternalImport reports whether an import names a package of a module this
// scan read. A declared nested module's own path counts as internal too: its
// packages were scanned, so a dependency inside it is an architectural edge,
// not an external module.
func (g *Graph) isInternalImport(importPath string) bool {
	if importPath == g.Module || strings.HasPrefix(importPath, g.Module+"/") {
		return true
	}
	for _, modulePath := range g.NestedModuleByDir {
		if importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/") {
			return true
		}
	}
	return false
}

func (g *Graph) isStandardLibrary(importPath string) bool {
	if g.isInternalImport(importPath) {
		return false
	}
	first := strings.SplitN(importPath, "/", 2)[0]
	return !strings.Contains(first, ".")
}

// moduleFor answers which module a package's external import is declared by. The
// answer is the importing package's own module: a nested module's dependencies
// live in its go.mod, not in the root module's.
func (g *Graph) moduleFor(pkg *Package, importPath string) string {
	candidates := g.ModuleRequires[pkg.Module]
	best := ""
	for _, module := range candidates {
		if importPath == module || strings.HasPrefix(importPath, module+"/") {
			if len(module) > len(best) {
				best = module
			}
		}
	}
	return best
}

func packageHasTestFile(pkg *Package) bool {
	for _, file := range pkg.Files {
		if strings.HasSuffix(file.Name, "_test.go") {
			return true
		}
	}
	return false
}

func sortFindings(findings []Finding) {
	sort.SliceStable(findings, func(left, right int) bool {
		if findings[left].File != findings[right].File {
			return findings[left].File < findings[right].File
		}
		if findings[left].Line != findings[right].Line {
			return findings[left].Line < findings[right].Line
		}
		if findings[left].Code != findings[right].Code {
			return findings[left].Code < findings[right].Code
		}
		return findings[left].Message < findings[right].Message
	})
}
