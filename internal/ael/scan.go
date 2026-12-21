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
	Root    string
	Module  string
	Modules []string
	// ModuleRequires is each read module's own go.mod require set. External
	// imports are declared by the module that contains the importing package,
	// not by the root module alone.
	ModuleRequires map[string][]string
	// NestedModuleByDir maps a directory that declares its own go.mod, and that
	// the declaration opted into reading, to that module's path.
	NestedModuleByDir map[string]string
	Packages          []*Package
	ByDir             map[string]*Package
	ByImportPath      map[string]*Package
	Scope             ScanScope
}

// Scope records what the scan read and what it deliberately did not read, so a
// "clean" report can be audited instead of trusted: a check that skipped a
// subtree must say so.
type ScanScope struct {
	Roots                []string `json:"roots"`
	Excluded             []string `json:"excluded,omitempty"`
	NestedModules        []string `json:"nestedModules,omitempty"`
	ReadNestedModules    []string `json:"readNestedModules,omitempty"`
	ExcludedDirectories  int      `json:"excludedDirectories"`
	Packages             int      `json:"packages"`
	Files                int      `json:"files"`
	FilesExcludedByBuild int      `json:"filesExcludedByBuildConstraints"`
}

// Package is one Go package directory.
type Package struct {
	ImportPath string
	Dir        string
	// Module is the Go module this package belongs to: the root module, or a
	// nested module the declaration opted into reading.
	Module        string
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
	nested, err := readDeclaredNestedModules(absolute, roots, doc)
	if err != nil {
		return nil, err
	}
	graph := &Graph{
		Root:              absolute,
		Module:            module,
		Modules:           modules,
		ModuleRequires:    map[string][]string{module: modules},
		NestedModuleByDir: nested.dirs,
		ByDir:             map[string]*Package{},
		ByImportPath:      map[string]*Package{},
		Scope: ScanScope{
			Roots:    append([]string(nil), roots...),
			Excluded: append([]string(nil), doc.Excludes...),
		},
	}
	for modulePath, requires := range nested.requires {
		graph.ModuleRequires[modulePath] = requires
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
	sort.Strings(graph.Scope.ReadNestedModules)
	return graph, nil
}

// declaredNested is the set of nested modules the declaration opted into, keyed
// by directory, with each module's own require set.
type declaredNested struct {
	dirs     map[string]string
	requires map[string][]string
}

// readDeclaredNestedModules validates the directories the declaration opts into
// reading. A declared entry must be a plain relative directory inside one scan
// root, must not be excluded or skipped, must carry its own go.mod, and must not
// nest inside another declared entry. Reading a tree that is not a module, or
// silently ignoring a misspelled path, would make the declaration claim a scope
// the scan cannot honour.
func readDeclaredNestedModules(root string, roots []string, doc *Document) (declaredNested, error) {
	out := declaredNested{dirs: map[string]string{}, requires: map[string][]string{}}
	for _, declared := range doc.NestedModules {
		dir, err := safeRelativePath(declared)
		if err != nil {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q: %w", declared, err)
		}
		if dir == "." {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q is the root module itself", declared)
		}
		if skippedDirectoryNames[path.Base(dir)] {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q is a directory the scan never reads", declared)
		}
		if excludedDir(dir, doc.Excludes) {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q is excluded by the declaration", declared)
		}
		inside := false
		for _, scanRoot := range roots {
			if directoryWithin(dir, scanRoot) {
				inside = true
				break
			}
		}
		if !inside {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q is outside the scan roots", declared)
		}
		if _, exists := out.dirs[dir]; exists {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q is declared twice", declared)
		}
		for previous := range out.dirs {
			if directoryWithin(dir, previous) || directoryWithin(previous, dir) {
				return declaredNested{}, fmt.Errorf("ael: nestedModules entries %q and %q nest", previous, dir)
			}
		}
		absolute := filepath.Join(root, filepath.FromSlash(dir))
		if _, err := os.Stat(filepath.Join(absolute, "go.mod")); err != nil {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q has no go.mod: %w", declared, err)
		}
		modulePath, requires, err := readGoMod(absolute)
		if err != nil {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q: %w", declared, err)
		}
		if modulePath == "" {
			return declaredNested{}, fmt.Errorf("ael: nestedModules entry %q declares no module", declared)
		}
		out.dirs[dir] = modulePath
		out.requires[modulePath] = requires
	}
	return out, nil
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
				required, err := unquoteGoModPath(match[1])
				if err != nil {
					return "", nil, fmt.Errorf("ael: read a require line: %w", err)
				}
				modules = append(modules, required)
			}
			continue
		}
		if match := requireLine.FindStringSubmatch(line); match != nil {
			required, err := unquoteGoModPath(match[1])
			if err != nil {
				return "", nil, fmt.Errorf("ael: read a require line: %w", err)
			}
			modules = append(modules, required)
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
	type scanTarget struct {
		dir        string
		module     string
		moduleRoot string
	}
	repositories := []scanTarget{}
	targetFor := func(relative string) scanTarget {
		// The nearest declared nested module containing this directory decides
		// the module whose path prefixes its packages; otherwise the root module
		// does.
		best := ""
		for dir := range g.NestedModuleByDir {
			if directoryWithin(relative, dir) && len(dir) > len(best) {
				best = dir
			}
		}
		if best == "" {
			return scanTarget{dir: relative, module: g.Module, moduleRoot: "."}
		}
		return scanTarget{dir: relative, module: g.NestedModuleByDir[best], moduleRoot: best}
	}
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
			repositories = append(repositories, targetFor(relative))
			return nil
		}
		if skippedDirectoryNames[path.Base(relative)] {
			return filepath.SkipDir
		}
		if excludedDir(relative, excludes) {
			g.Scope.ExcludedDirectories++
			return filepath.SkipDir
		}
		// A directory with its own go.mod is another module. The declaration may
		// opt that tree in by naming it; without the entry its packages are built
		// by that module, not by this one, so the walk skips and reports it.
		if _, declared := g.NestedModuleByDir[relative]; declared {
			g.Scope.ReadNestedModules = append(g.Scope.ReadNestedModules, relative)
			// The module's root directory can hold a package of its own.
			repositories = append(repositories, targetFor(relative))
			return nil
		}
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			g.Scope.NestedModules = append(g.Scope.NestedModules, relative)
			return filepath.SkipDir
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("ael: inspect module boundary %q: %w", relative, err)
		}
		repositories = append(repositories, targetFor(relative))
		return nil
	})
	if err != nil {
		return fmt.Errorf("ael: walk %s: %w", scanRoot, err)
	}
	for _, target := range repositories {
		if err := g.scanPackage(target.dir, target.module, target.moduleRoot); err != nil {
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

func (g *Graph) scanPackage(dir, modulePath, moduleRoot string) error {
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

	importPath := modulePath
	if dir != moduleRoot {
		if moduleRoot == "." {
			importPath = modulePath + "/" + dir
		} else {
			importPath = modulePath + "/" + strings.TrimPrefix(dir, moduleRoot+"/")
		}
	}
	pkg := &Package{
		ImportPath:    importPath,
		Dir:           dir,
		Module:        modulePath,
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
