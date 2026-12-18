package ael

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// skippedDirectoryNames are directories that never belong to the architecture:
// version-control metadata, dependency caches and local scratch. The declaration
// may exclude more; it may not include these.
var skippedDirectoryNames = map[string]bool{
	".git":         true,
	".gotmp":       true,
	".scratch":     true,
	".stage":       true,
	".tmp":         true,
	"node_modules": true,
	"vendor":       true,
	".gomodcache":  true,
	// A testdata directory is fixture input, not a package of the module's
	// architecture. Go itself never builds it into the program.
	"testdata": true,
}

// Graph is the repository as the scanner read it: packages, their files and the
// imports each file declares. It holds facts only; the declaration decides what
// the facts should have been.
type Graph struct {
	Root         string
	Module       string
	Modules      []string
	Packages     []*Package
	ByDir        map[string]*Package
	ByImportPath map[string]*Package
	Scope        ScanScope
}

// Scope records what the scan read and what it deliberately did not read, so a
// "clean" report can be audited instead of trusted: a check that skipped a
// subtree must say so.
type ScanScope struct {
	Roots                []string `json:"roots"`
	Excluded             []string `json:"excluded,omitempty"`
	NestedModules        []string `json:"nestedModules,omitempty"`
	ExcludedDirectories  int      `json:"excludedDirectories"`
	Packages             int      `json:"packages"`
	Files                int      `json:"files"`
	FilesExcludedByBuild int      `json:"filesExcludedByBuildConstraints"`
}

// Package is one Go package directory.
type Package struct {
	ImportPath    string
	Dir           string
	Files         []PackageFile
	HasPackageDoc bool
	TestFunctions []string
	// Command is true when the package is package main: a program, not a
	// library a caller composes.
	Command bool
}

// PackageFile is one .go file that belongs to a package.
type PackageFile struct {
	Path      string
	Absolute  string
	Name      string
	Generated bool
	Imports   []ImportRef
}

// ImportRef is one import declaration in one file.
type ImportRef struct {
	Path string
	Line int
}

// Scan walks the roots the declaration names and parses every Go package it
// finds. A file it cannot parse, a go.mod it cannot read and a module line it
// does not understand are errors: a check that skipped an unreadable file would
// call a repository clean by not looking at it.
//
// The module path is read from the scanned repository's go.mod rather than from
// a module name compiled into this checker. AEL runs against the repository it
// is pointed at — TEI itself, a Plugin module, or a customer's own code — so the
// module path is graph evidence. A declaration that pins Document.Module is
// checked against it; a declaration that does not stays generic. Naming one
// repository's module in the checker itself would make AEL applicable to exactly
// that repository.
func Scan(root string, doc *Document) (*Graph, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("ael: resolve root: %w", err)
	}
	module, modules, err := readGoMod(absolute)
	if err != nil {
		return nil, err
	}
	if doc.Module != "" && doc.Module != module {
		return nil, fmt.Errorf("ael: declaration %q was written for module %q; the checked go.mod declares %q",
			doc.Name, doc.Module, module)
	}

	roots := make([]string, 0, len(doc.Roots))
	for _, declared := range doc.Roots {
		root, err := safeRelativePath(declared)
		if err != nil {
			return nil, fmt.Errorf("ael: root %q: %w", declared, err)
		}
		for _, previous := range roots {
			if directoryWithin(root, previous) || directoryWithin(previous, root) {
				return nil, fmt.Errorf("ael: overlapping scan roots %q and %q", previous, root)
			}
		}
		roots = append(roots, root)
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	graph := &Graph{
		Root:         absolute,
		Module:       module,
		Modules:      modules,
		ByDir:        map[string]*Package{},
		ByImportPath: map[string]*Package{},
		Scope: ScanScope{
			Roots:    append([]string(nil), roots...),
			Excluded: append([]string(nil), doc.Excludes...),
		},
	}
	for _, scanRoot := range roots {
		if err := graph.scanRoot(scanRoot, doc.Excludes); err != nil {
			return nil, err
		}
	}
	sort.Slice(graph.Packages, func(left, right int) bool {
		return graph.Packages[left].Dir < graph.Packages[right].Dir
	})
	graph.Scope.Packages = len(graph.Packages)
	for _, pkg := range graph.Packages {
		graph.Scope.Files += len(pkg.Files)
	}
	sort.Strings(graph.Scope.NestedModules)
	return graph, nil
}

// unquoteGoModPath accepts the two spellings go.mod allows for a module path: a
// bare token, or a double-quoted string. The scanned value is compared with the
// declaration's pinned module, so keeping the quotes would turn a legitimate
// quoted module line into a false mismatch and, in the generic mode, would make
// every internal import look external.
func unquoteGoModPath(token string) (string, error) {
	if !strings.HasPrefix(token, `"`) {
		return token, nil
	}
	value, err := strconv.Unquote(token)
	if err != nil {
		return "", fmt.Errorf("invalid quoted module path %q: %w", token, err)
	}
	if value == "" {
		return "", fmt.Errorf("module path is empty")
	}
	return value, nil
}

// readGoMod reads the module line and the require block. Indirect modules count
// too: an import of a module go.mod already pins is declared, whether or not the
// repository itself authored the pin.
func readGoMod(root string) (string, []string, error) {
	file, err := os.Open(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", nil, fmt.Errorf("ael: read go.mod: %w", err)
	}
	defer file.Close()

	var module string
	var modules []string
	inRequire := false
	requireLine := regexp.MustCompile(`^\s*require\s+([^\s]+)\s+v[^\s]+`)
	moduleLine := regexp.MustCompile(`^\s*module\s+([^\s]+)`)
	blockLine := regexp.MustCompile(`^\s*([^\s]+)\s+v[^\s]+`)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "//") || line == "" {
			continue
		}
		if match := moduleLine.FindStringSubmatch(line); match != nil {
			unquoted, err := unquoteGoModPath(match[1])
			if err != nil {
				return "", nil, fmt.Errorf("ael: read the module line: %w", err)
			}
			module = unquoted
			continue
		}
		if strings.HasPrefix(line, "require (") {
			inRequire = true
			continue
		}
		if inRequire {
			if line == ")" {
				inRequire = false
				continue
			}
			if match := blockLine.FindStringSubmatch(line); match != nil {
				modules = append(modules, match[1])
			}
			continue
		}
		if match := requireLine.FindStringSubmatch(line); match != nil {
			modules = append(modules, match[1])
		}
	}
	if err := scanner.Err(); err != nil {
		return "", nil, fmt.Errorf("ael: read go.mod: %w", err)
	}
	if module == "" {
		return "", nil, fmt.Errorf("ael: go.mod declares no module")
	}
	sort.Strings(modules)
	return module, modules, nil
}

func (g *Graph) scanRoot(scanRoot string, excludes []string) error {
	absolute := filepath.Join(g.Root, filepath.FromSlash(scanRoot))
	// WalkDir does not follow a directory symlink, but it would follow one
	// in a parent of an explicitly selected root. Check each path component.
	if scanRoot != "." {
		current := g.Root
		parts := strings.Split(scanRoot, "/")
		for i, part := range parts {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil {
				return fmt.Errorf("ael: scan root %q: %w", scanRoot, err)
			}
			if !info.IsDir() {
				return fmt.Errorf("ael: scan root %q contains a non-directory or symbolic link: %s", scanRoot, current)
			}
			if i < len(parts)-1 {
				relative := strings.Join(parts[:i+1], "/")
				if skippedDirectoryNames[part] || excludedDir(relative, excludes) {
					return fmt.Errorf("ael: scan root %q is inside excluded directory %q", scanRoot, relative)
				}
				if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
					return fmt.Errorf("ael: scan root %q is inside nested module %q", scanRoot, relative)
				} else if !os.IsNotExist(err) {
					return fmt.Errorf("ael: inspect module boundary %q: %w", relative, err)
				}
			}
		}
	}
	repositories := []string{}
	err := filepath.WalkDir(absolute, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(g.Root, current)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == "." {
			repositories = append(repositories, relative)
			return nil
		}
		if skippedDirectoryNames[path.Base(relative)] {
			return filepath.SkipDir
		}
		if excludedDir(relative, excludes) {
			g.Scope.ExcludedDirectories++
			return filepath.SkipDir
		}
		// A directory with its own go.mod is another module: its packages are
		// built by that module, not by the module this declaration describes.
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			g.Scope.NestedModules = append(g.Scope.NestedModules, relative)
			return filepath.SkipDir
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("ael: inspect module boundary %q: %w", relative, err)
		}
		repositories = append(repositories, relative)
		return nil
	})
	if err != nil {
		return fmt.Errorf("ael: walk %s: %w", scanRoot, err)
	}
	for _, dir := range repositories {
		if err := g.scanPackage(dir); err != nil {
			return err
		}
	}
	return nil
}

// excludedDir reports whether a relative directory is excluded by the
// declaration. A pattern without a wildcard is a directory prefix; a pattern
// with one is matched against the whole relative path.
func excludedDir(relative string, excludes []string) bool {
	for _, exclude := range excludes {
		exclude = path.Clean(exclude)
		if exclude == "." {
			continue
		}
		if strings.ContainsAny(exclude, "*?[") {
			if matched, _ := path.Match(exclude, relative); matched {
				return true
			}
			continue
		}
		if relative == exclude || strings.HasPrefix(relative, exclude+"/") {
			return true
		}
	}
	return false
}

func (g *Graph) scanPackage(dir string) error {
	entries, err := os.ReadDir(filepath.Join(g.Root, filepath.FromSlash(dir)))
	if err != nil {
		return fmt.Errorf("ael: read %s: %w", dir, err)
	}
	var files []PackageFile
	var testFunctions []string
	hasDoc := false
	command := false
	found := false
	buildContext := build.Default
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		// A file whose build constraints exclude the current build is not part
		// of the program this check reads. Its imports and symbols belong to a
		// configuration the declaration did not ask about, so they are not
		// judged against the default build's module set.
		match, err := buildContext.MatchFile(filepath.Join(g.Root, filepath.FromSlash(dir)), entry.Name())
		if err != nil {
			return fmt.Errorf("ael: evaluate build constraints for %s/%s: %w", dir, entry.Name(), err)
		}
		if !match {
			g.Scope.FilesExcludedByBuild++
			continue
		}
		found = true
		relative := path.Join(dir, entry.Name())
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, filepath.Join(g.Root, filepath.FromSlash(relative)), nil, parser.ParseComments)
		if err != nil {
			return fmt.Errorf("ael: parse %s: %w", relative, err)
		}
		if parsed.Doc != nil && !strings.HasSuffix(entry.Name(), "_test.go") {
			hasDoc = true
		}
		if parsed.Name.Name == "main" {
			command = true
		}
		if strings.HasSuffix(entry.Name(), "_test.go") {
			for _, declaration := range parsed.Decls {
				if function, ok := declaration.(*ast.FuncDecl); ok && function.Recv == nil {
					if strings.HasPrefix(function.Name.Name, "Test") {
						testFunctions = append(testFunctions, function.Name.Name)
					}
				}
			}
		}
		file := PackageFile{
			Path:      relative,
			Absolute:  filepath.Join(g.Root, filepath.FromSlash(relative)),
			Name:      entry.Name(),
			Generated: generatedFile(filepath.Join(g.Root, filepath.FromSlash(relative))),
		}
		for _, imported := range parsed.Imports {
			importPath, err := unquoteImport(imported)
			if err != nil {
				return fmt.Errorf("ael: %s: %w", relative, err)
			}
			file.Imports = append(file.Imports, ImportRef{
				Path: importPath,
				Line: fileSet.Position(imported.Pos()).Line,
			})
		}
		files = append(files, file)
	}
	if !found {
		return nil
	}
	sort.Slice(files, func(left, right int) bool { return files[left].Name < files[right].Name })

	importPath := g.Module
	if dir != "." {
		importPath = g.Module + "/" + dir
	}
	pkg := &Package{
		ImportPath:    importPath,
		Dir:           dir,
		Files:         files,
		HasPackageDoc: hasDoc,
		TestFunctions: testFunctions,
		Command:       command,
	}
	g.Packages = append(g.Packages, pkg)
	g.ByDir[dir] = pkg
	g.ByImportPath[importPath] = pkg
	return nil
}

func unquoteImport(imported *ast.ImportSpec) (string, error) {
	if imported.Path == nil {
		return "", fmt.Errorf("import without a path")
	}
	value, err := strconv.Unquote(imported.Path.Value)
	if err != nil {
		return "", fmt.Errorf("invalid import path literal: %w", err)
	}
	if value == "" {
		return "", fmt.Errorf("import with an empty path")
	}
	return value, nil
}

func generatedFile(absolute string) bool {
	file, err := os.Open(absolute)
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for line := 0; line < 5 && scanner.Scan(); line++ {
		text := scanner.Text()
		if strings.Contains(text, "Code generated") && strings.Contains(text, "DO NOT EDIT") {
			return true
		}
	}
	return false
}
