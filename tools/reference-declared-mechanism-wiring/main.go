// Command reference-declared-mechanism-wiring measures which exported functions
// in internal/ are reachable from the command packages by following the call
// graph, and prints the ones that are not.
//
// It exists because counting call sites by name is not enough. §12 of
// plan/design/DECLARED_MECHANISM_PRODUCTION_WIRING_AUDIT_2026-12-08.md records
// the case that motivated this: `execution.RunPlanBound` has had zero qualified
// call sites since 2026-12-05, and yet it is reached in production, because a
// new entry point (`RunPlanThroughCommands`) was added that calls it unqualified
// from inside the package. The name-based count could not see that.
//
// The two methods fail in different directions, and that is why both are used:
//
//   - counting `package.Function(` sites is sound for "no external caller" but
//     unsound for "not wired": a new entry point calling an old name from inside
//     its own package leaves the count at zero.
//   - this call graph is sound for "reachable" (every edge comes from real call
//     syntax) but unsound for "not reachable": it does not follow interface
//     method dispatch, function values passed as callbacks, or reflection. Its
//     not-reachable list therefore contains false positives.
//
// So: reachable is trustworthy here; not-reachable is a candidate list that
// still needs reading.
//
// The graph is built from the AST, per function, over production files only
// (_test.go excluded). A call resolves to a declaration in the same package for
// an unqualified call, and to the imported package for `alias.Function(`
// (aliases are resolved through the file's imports). A selector on a value is
// treated as a same-package name, which cannot resolve method dispatch and is
// why interface-mediated calls are missed.
//
// Usage:
//
//	go run ./tools/reference-declared-mechanism-wiring        # the list
//	go run ./tools/reference-declared-mechanism-wiring -n 100 # longer list
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// packageFiles is the part of `go list -json` output that this tool reads.
type packageFiles struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	CgoFiles   []string
}

// Finding is one exported function that the call graph did not reach.
type Finding struct {
	Package string
	Func    string
}

func (f Finding) String() string { return f.Package + "." + f.Func }

// callSite is one call expression made inside a function body.
type callSite struct {
	qualified bool
	qualifier string // the local alias, when the call is `alias.Function(`
	name      string
}

// function is one declared function and the calls its body makes.
type function struct {
	pkg     string
	name    string
	imports map[string]string // local alias -> tei import path
	calls   []callSite
}

// listPackages enumerates the module's packages with the file list the go tool
// already filtered for the current build.
func listPackages(root string) (map[string]packageFiles, error) {
	// The graph must not depend on the machine that runs the tool: platform
	// files (e.g. *_linux.go) change the file list, so the measurement pins
	// GOOS/GOARCH to the values repository-health's runner uses.
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	packages := map[string]packageFiles{}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var p packageFiles
		if err := dec.Decode(&p); err != nil {
			break
		}
		packages[p.ImportPath] = p
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("go list returned no packages; the measurement would be empty")
	}
	return packages, nil
}

// buildGraph parses the production files of every package and returns the
// declared functions, keyed by package and name.
func buildGraph(root string, packages map[string]packageFiles) (map[string]*function, map[string]map[string]bool, error) {
	fset := token.NewFileSet()
	functions := map[string]*function{}
	declared := map[string]map[string]bool{}

	for path, p := range packages {
		names := append(append([]string{}, p.GoFiles...), p.CgoFiles...)
		if len(names) == 0 {
			continue
		}
		if declared[path] == nil {
			declared[path] = map[string]bool{}
		}
		imports := map[string]string{}
		var files []*ast.File
		for _, name := range names {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				return nil, nil, fmt.Errorf("parse %s: %w", filepath.Join(p.Dir, name), err)
			}
			files = append(files, f)
			for _, imp := range f.Imports {
				ip := strings.Trim(imp.Path.Value, `"`)
				if !strings.HasPrefix(ip, "tei/") {
					continue
				}
				alias := ip[strings.LastIndex(ip, "/")+1:]
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				imports[alias] = ip
			}
		}
		for _, f := range files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn := &function{pkg: path, name: fd.Name.Name, imports: imports}
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					ce, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					switch call := ce.Fun.(type) {
					case *ast.Ident:
						fn.calls = append(fn.calls, callSite{name: call.Name})
					case *ast.SelectorExpr:
						base, isIdent := call.X.(*ast.Ident)
						if isIdent {
							if _, isImport := imports[base.Name]; isImport {
								fn.calls = append(fn.calls, callSite{qualified: true, qualifier: base.Name, name: call.Sel.Name})
								return true
							}
						}
						// A method on the value a package function returned,
						// e.g. `syntax.NewParser(src).ParseStandardComponent()`.
						// The receiver's type is not needed: the constructor is
						// called through an import, so the method is attributed
						// to that package. Without this, the method name fell
						// through to the same-package rule below, was looked up
						// in the CALLER's package, and a declaration that is
						// called from production code was reported unreached
						// (#8810: internal/syntax.ParseStandard*).
						if inner, isCall := call.X.(*ast.CallExpr); isCall {
							if sel, isSel := inner.Fun.(*ast.SelectorExpr); isSel {
								if id, isID := sel.X.(*ast.Ident); isID {
									if _, isImport := imports[id.Name]; isImport {
										fn.calls = append(fn.calls, callSite{qualified: true, qualifier: id.Name, name: call.Sel.Name})
										return true
									}
								}
							}
						}
						// A method call on a value. It cannot be resolved without
						// type information, so the name is treated as a
						// same-package candidate, which only ever adds edges.
						fn.calls = append(fn.calls, callSite{name: call.Sel.Name})
					}
					return true
				})
				declared[path][fd.Name.Name] = true
				functions[key(path, fd.Name.Name)] = fn
			}
		}
	}
	return functions, declared, nil
}

func key(pkg, name string) string { return pkg + "|" + name }

// reachable walks the call graph from every function declared in cmd/.
//
// cmd/ is the root because it is the only place a program starts. Functions
// there are all treated as roots: which of them the Go runtime calls first is
// not what the measurement is about.
func reachable(functions map[string]*function, declared map[string]map[string]bool) map[string]bool {
	seen := map[string]bool{}
	var queue []string
	for pkg, names := range declared {
		if !strings.HasPrefix(pkg, "tei/cmd/") {
			continue
		}
		for name := range names {
			queue = append(queue, key(pkg, name))
		}
	}
	for len(queue) > 0 {
		k := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[k] {
			continue
		}
		seen[k] = true
		fn := functions[k]
		if fn == nil {
			continue
		}
		for _, c := range fn.calls {
			if c.qualified {
				imp, ok := fn.imports[c.qualifier]
				if !ok || !declared[imp][c.name] {
					continue
				}
				queue = append(queue, key(imp, c.name))
				continue
			}
			if declared[fn.pkg][c.name] {
				queue = append(queue, key(fn.pkg, c.name))
			}
		}
	}
	return seen
}

// Unreachable returns the exported functions of internal/ that the call graph
// did not reach, sorted by name.
func Unreachable(root string) ([]Finding, error) {
	packages, err := listPackages(root)
	if err != nil {
		return nil, err
	}
	functions, declared, err := buildGraph(root, packages)
	if err != nil {
		return nil, err
	}
	seen := reachable(functions, declared)

	var out []Finding
	for pkg, names := range declared {
		if !strings.HasPrefix(pkg, "tei/internal/") {
			continue
		}
		for name := range names {
			if !ast.IsExported(name) || seen[key(pkg, name)] {
				continue
			}
			out = append(out, Finding{Package: strings.TrimPrefix(pkg, "tei/"), Func: name})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out, nil
}

// CountByPackage groups findings by package and counts them. The counts feed
// the dead-declaration ratchet: a package whose count grows has gained
// declarations that nothing calls.
func CountByPackage(findings []Finding) map[string]int {
	counts := map[string]int{}
	for _, f := range findings {
		counts[f.Package]++
	}
	return counts
}

// LoadBaseline reads a per-package count baseline written by WriteBaseline.
func LoadBaseline(path string) (map[string]int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var counts map[string]int
	if err := json.Unmarshal(raw, &counts); err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	if len(counts) == 0 {
		return nil, fmt.Errorf("baseline %s holds no packages; regenerate it", path)
	}
	return counts, nil
}

// WriteBaseline writes the per-package counts as JSON for the ratchet test.
func WriteBaseline(path string, counts map[string]int) error {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	raw, err := json.MarshalIndent(counts, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

func main() {
	limit := flag.Int("n", 40, "how many findings to print")
	root := flag.String("root", ".", "module root to measure")
	writeBaseline := flag.String("write-baseline", "", "write the per-package not-reached counts to this JSON path and exit")
	flag.Parse()

	findings, err := Unreachable(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if *writeBaseline != "" {
		if err := WriteBaseline(*writeBaseline, CountByPackage(findings)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Printf("wrote per-package counts for %d findings to %s\n", len(findings), *writeBaseline)
		return
	}
	fmt.Printf("internal exported funcs the call graph did not reach from cmd/: %d\n", len(findings))
	fmt.Println("Not reached is a candidate list: interface dispatch, callbacks and reflection are not followed.")
	for i, f := range findings {
		if i >= *limit {
			fmt.Printf("  ... and %d more\n", len(findings)-*limit)
			break
		}
		fmt.Printf("  %s\n", f)
	}
}
