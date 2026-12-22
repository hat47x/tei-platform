// Package ael reads and checks Architecture & Engineering Language (AEL)
// declarations.
//
// An AEL declaration states, in one document, what the repository's
// architecture is (components and layers), which dependencies are allowed, which
// implementation conventions hold, which design constraints must not be broken,
// and which verification conditions must exist. Check compares the declaration
// with the repository as it is on disk and reports every place the two disagree.
//
// The package reads source; it does not build, run tests, or write. A
// verification condition that names a test only proves the test declaration
// exists; running it is a separate, explicit step.
package ael

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

// DocumentVersion is the only declaration shape this package accepts. A
// declaration that names another version is refused instead of being read with
// guessed semantics.
const DocumentVersion = "tei.ael/v0"

// Document is one AEL declaration. Every section answers one question the
// objective asks: architecture (Components, Layers), dependencies (Layers'
// MayDependOn, AllowedEdges, Modules), implementation conventions
// (Conventions), design constraints (Constraints), and verification conditions
// (Verifications).
type Document struct {
	Version string `json:"version"`
	Name    string `json:"name"`
	// Module optionally pins the Go module path this declaration was written
	// for. When set, the scanner refuses a repository whose go.mod declares a
	// different module instead of judging a tree the author did not mean. An
	// omitted Module keeps the checker generic: it reads whatever go.mod the
	// root has, which is what a customer repository with its own declaration
	// needs. Pinning it is how a caller turns a "wrong root" mistake into
	// exit 2 instead of a report about the wrong repository.
	Module string `json:"module,omitempty"`
	// Roots are directories relative to the check root that are scanned for Go
	// packages. An empty list means ["."].
	Roots []string `json:"roots,omitempty"`
	// NestedModules names directories whose own go.mod makes them separate Go
	// modules, which the declaration wants read as part of this architecture.
	// Without an entry the scanner skips such a tree and only reports that it
	// did, because another module is a separate build unit. An entry opts that
	// tree in: its packages are scanned, owned by the component whose path
	// contains it, and its external imports are judged against that module's own
	// go.mod. This is opt-in so a declaration that names nothing keeps the
	// previous scope.
	NestedModules []string `json:"nestedModules,omitempty"`
	// Excludes are path prefixes, or glob patterns when they contain a wildcard,
	// that name directories AEL does not own.
	Excludes      []string       `json:"excludes,omitempty"`
	Components    []Component    `json:"components"`
	Dependencies  Dependencies   `json:"dependencies"`
	Conventions   []Convention   `json:"conventions,omitempty"`
	Constraints   []Constraint   `json:"constraints,omitempty"`
	Verifications []Verification `json:"verifications,omitempty"`
}

// Component is one architectural unit. Paths are directory prefixes relative to
// the check root; a package belongs to the component whose prefix contains it.
// Layer names an entry in Dependencies.Layers.
type Component struct {
	ID          string   `json:"id"`
	Layer       string   `json:"layer"`
	Description string   `json:"description,omitempty"`
	Paths       []string `json:"paths"`
	// Exclude names paths inside Paths that this component does not own, so a
	// broad component can leave a separable sub-tree to its own component
	// without enumerating every sibling directory.
	Exclude []string `json:"exclude,omitempty"`
}

// Layer is one rank in the dependency order. A component may import another
// component only when its layer names that component's layer in MayDependOn, or
// when AllowedEdges names the pair. The empty list means "imports nothing
// outside its own layer".
type Layer struct {
	ID          string   `json:"id"`
	Description string   `json:"description,omitempty"`
	MayDependOn []string `json:"mayDependOn,omitempty"`
}

// Edge is an explicit allowance between two components, for the pairs a layer
// order cannot express.
type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Reason states why the layer order cannot express this pair, so a reader
	// of the declaration sees the justification instead of inferring it.
	Reason string `json:"reason,omitempty"`
}

// Modules states the external-module policy. Declared is the set of modules
// go.mod already pins; "declared" is the default and needs no entry. Forbid
// names modules that may be pinned yet must not be imported.
type Modules struct {
	Forbid []string `json:"forbid,omitempty"`
}

// Dependencies is the dependency part of the declaration.
type Dependencies struct {
	Layers       []Layer `json:"layers"`
	AllowedEdges []Edge  `json:"allowedEdges,omitempty"`
	Modules      Modules `json:"modules,omitempty"`
}

// Scope selects the components a rule applies to. An empty Components list means
// every component.
type Scope struct {
	Components []string `json:"components,omitempty"`
}

// Convention is one mechanically checkable implementation convention.
type Convention struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Scope  Scope  `json:"scope,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Pattern is a file-name glob for kind file-naming.
	Pattern string `json:"pattern,omitempty"`
	// IncludeTests controls whether *_test.go files are checked by
	// file-naming. The default is true.
	IncludeTests *bool `json:"includeTests,omitempty"`
}

// Constraint is one design constraint that must not be broken.
type Constraint struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Scope  Scope  `json:"scope,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Import is an exact import path, or a path prefix when ImportPrefix is set,
	// for kind forbidden-import.
	Import       string `json:"import,omitempty"`
	ImportPrefix bool   `json:"importPrefix,omitempty"`
	// Symbol is a selector name such as "os.Exit", for kind forbidden-symbol.
	Symbol string `json:"symbol,omitempty"`
	// Severity is "error" (the default) or "warning". A warning documents
	// known debt without failing the check; it is not a permission.
	Severity string `json:"severity,omitempty"`
	// IncludeGenerated makes a constraint apply to generated files too. The
	// default is false: a generated file is not an authoring decision.
	IncludeGenerated bool `json:"includeGenerated,omitempty"`
	// IncludeTests controls whether *_test.go files are checked. The default
	// differs by kind, because the two kinds assert different things: an import
	// constraint is about the library a consumer compiles, so a test's import
	// does not ship and the default is true (a test still compiles into the
	// package's test binary); a symbol constraint is about a decision the
	// authoring code makes, so the default is false.
	IncludeTests *bool `json:"includeTests,omitempty"`
	// IncludeMainPackages makes a constraint apply to package main too. The
	// default is false: a generator program under internal/ is still a program
	// that decides its own exit, while the rule is about libraries that a
	// caller composes.
	IncludeMainPackages bool `json:"includeMainPackages,omitempty"`
}

// Verification is one verification condition.
type Verification struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
	// Package is the Go import path for kind test-presence.
	Package string `json:"package,omitempty"`
	// Test is the test function name for kind test-presence.
	Test string `json:"test,omitempty"`
	// Command is the argv[0] a verify step runs for kind command. It is executed
	// without a shell, in the check root.
	Command string `json:"command,omitempty"`
	// Args are the command's arguments.
	Args []string `json:"args,omitempty"`
	// TimeoutSeconds bounds one command run. Zero means 600 seconds.
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`
	// ExpectExitCode is the exit code a passing run produces. Zero is the
	// default and means "the command exits 0".
	ExpectExitCode int `json:"expectExitCode,omitempty"`
	// ExpectOutputContains, when set, must appear in the combined output of a
	// run that is otherwise passing.
	ExpectOutputContains string `json:"expectOutputContains,omitempty"`
}

// Parse reads one declaration strictly: unknown fields, a version the package
// does not implement, and trailing JSON are refused rather than ignored.
func Parse(data []byte) (*Document, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var doc Document
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("ael: decode declaration: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("ael: declaration has trailing content after the first JSON value")
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}

// Load reads a declaration from disk and returns the exact bytes it read, so a
// report can name the declaration by digest instead of by a re-read that might
// have changed.
func Load(declarationPath string) (*Document, []byte, error) {
	data, err := os.ReadFile(declarationPath)
	if err != nil {
		return nil, nil, fmt.Errorf("ael: read declaration: %w", err)
	}
	doc, err := Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", declarationPath, err)
	}
	return doc, data, nil
}

// Validate refuses a declaration that this package cannot check exactly. It
// checks identity, references and the small closed value sets of every rule
// kind, so Check never has to guess what a field meant.
func (d *Document) Validate() error {
	if d.Version != DocumentVersion {
		return fmt.Errorf("ael: unsupported declaration version %q; this check implements %q", d.Version, DocumentVersion)
	}
	if strings.TrimSpace(d.Name) == "" {
		return fmt.Errorf("ael: declaration name is required")
	}
	for _, root := range d.Roots {
		if _, err := safeRelativePath(root); err != nil {
			return fmt.Errorf("ael: root %q: %w", root, err)
		}
	}
	for _, exclude := range d.Excludes {
		if _, err := safeRelativePath(exclude); err != nil {
			return fmt.Errorf("ael: exclude %q: %w", exclude, err)
		}
	}

	componentIDs := map[string]Component{}
	for index, component := range d.Components {
		if strings.TrimSpace(component.ID) == "" {
			return fmt.Errorf("ael: components[%d].id is required", index)
		}
		if _, duplicate := componentIDs[component.ID]; duplicate {
			return fmt.Errorf("ael: duplicate component id %q", component.ID)
		}
		if len(component.Paths) == 0 {
			return fmt.Errorf("ael: component %q declares no paths", component.ID)
		}
		for _, componentPath := range component.Paths {
			if _, err := safeRelativePath(componentPath); err != nil {
				return fmt.Errorf("ael: component %q path %q: %w", component.ID, componentPath, err)
			}
			if strings.ContainsAny(componentPath, "*?[") {
				return fmt.Errorf("ael: component %q path %q uses a wildcard; component paths are directory prefixes", component.ID, componentPath)
			}
		}
		for _, excludedPath := range component.Exclude {
			if _, err := safeRelativePath(excludedPath); err != nil {
				return fmt.Errorf("ael: component %q exclude %q: %w", component.ID, excludedPath, err)
			}
			if strings.ContainsAny(excludedPath, "*?[") {
				return fmt.Errorf("ael: component %q exclude %q uses a wildcard; excludes are directory prefixes", component.ID, excludedPath)
			}
			within := false
			for _, componentPath := range component.Paths {
				if directoryWithin(strings.TrimSuffix(path.Clean(strings.ReplaceAll(excludedPath, "\\", "/")), "/"), componentPath) {
					within = true
					break
				}
			}
			if !within {
				return fmt.Errorf("ael: component %q excludes %q, which is outside its paths", component.ID, excludedPath)
			}
		}
		componentIDs[component.ID] = component
	}
	if len(componentIDs) == 0 {
		return fmt.Errorf("ael: at least one component is required")
	}

	layerIDs := map[string]Layer{}
	for index, layer := range d.Dependencies.Layers {
		if strings.TrimSpace(layer.ID) == "" {
			return fmt.Errorf("ael: dependencies.layers[%d].id is required", index)
		}
		if _, duplicate := layerIDs[layer.ID]; duplicate {
			return fmt.Errorf("ael: duplicate layer id %q", layer.ID)
		}
		layerIDs[layer.ID] = layer
	}
	for _, component := range d.Components {
		if strings.TrimSpace(component.Layer) == "" {
			return fmt.Errorf("ael: component %q declares no layer; every component must sit in the dependency order", component.ID)
		}
		if _, ok := layerIDs[component.Layer]; !ok {
			return fmt.Errorf("ael: component %q names undeclared layer %q", component.ID, component.Layer)
		}
	}
	for _, layer := range d.Dependencies.Layers {
		for _, dependency := range layer.MayDependOn {
			if _, ok := layerIDs[dependency]; !ok {
				return fmt.Errorf("ael: layer %q mayDependOn undeclared layer %q", layer.ID, dependency)
			}
			if dependency == layer.ID {
				return fmt.Errorf("ael: layer %q mayDependOn itself", layer.ID)
			}
		}
	}
	for _, edge := range d.Dependencies.AllowedEdges {
		if _, ok := componentIDs[edge.From]; !ok {
			return fmt.Errorf("ael: allowedEdges names undeclared component %q", edge.From)
		}
		if _, ok := componentIDs[edge.To]; !ok {
			return fmt.Errorf("ael: allowedEdges names undeclared component %q", edge.To)
		}
	}

	ruleIDs := map[string]bool{}
	addRule := func(id, section string) error {
		if strings.TrimSpace(id) == "" {
			return fmt.Errorf("ael: %s rule id is required", section)
		}
		if ruleIDs[id] {
			return fmt.Errorf("ael: duplicate rule id %q", id)
		}
		ruleIDs[id] = true
		return nil
	}
	for index, convention := range d.Conventions {
		if err := addRule(convention.ID, "conventions"); err != nil {
			return err
		}
		if err := validateScope(convention.Scope, componentIDs, fmt.Sprintf("conventions[%d] (%s)", index, convention.ID)); err != nil {
			return err
		}
		switch convention.Kind {
		case "file-naming":
			if convention.Pattern == "" {
				return fmt.Errorf("ael: convention %q needs a pattern", convention.ID)
			}
			if _, err := path.Match(convention.Pattern, "x"); err != nil {
				return fmt.Errorf("ael: convention %q pattern %q: %w", convention.ID, convention.Pattern, err)
			}
		case "package-documentation":
		case "test-file-presence":
		default:
			return fmt.Errorf("ael: convention %q has unsupported kind %q", convention.ID, convention.Kind)
		}
	}
	for index, constraint := range d.Constraints {
		if err := addRule(constraint.ID, "constraints"); err != nil {
			return err
		}
		if err := validateScope(constraint.Scope, componentIDs, fmt.Sprintf("constraints[%d] (%s)", index, constraint.ID)); err != nil {
			return err
		}
		switch constraint.Kind {
		case "forbidden-import":
			if constraint.Import == "" {
				return fmt.Errorf("ael: constraint %q needs an import", constraint.ID)
			}
		case "forbidden-symbol":
			if constraint.Symbol == "" {
				return fmt.Errorf("ael: constraint %q needs a symbol", constraint.ID)
			}
		default:
			return fmt.Errorf("ael: constraint %q has unsupported kind %q", constraint.ID, constraint.Kind)
		}
		if constraint.Severity != "" && constraint.Severity != SeverityError && constraint.Severity != SeverityWarning {
			return fmt.Errorf("ael: constraint %q has unsupported severity %q", constraint.ID, constraint.Severity)
		}
	}
	for _, verification := range d.Verifications {
		if err := addRule(verification.ID, "verifications"); err != nil {
			return err
		}
		switch verification.Kind {
		case "test-presence":
			if verification.Package == "" || verification.Test == "" {
				return fmt.Errorf("ael: verification %q needs package and test", verification.ID)
			}
		case "command":
			if verification.Command == "" {
				return fmt.Errorf("ael: verification %q needs a command", verification.ID)
			}
			if verification.TimeoutSeconds < 0 || verification.TimeoutSeconds > 3600 {
				return fmt.Errorf("ael: verification %q timeoutSeconds must be 0..3600", verification.ID)
			}
			if verification.ExpectExitCode < 0 || verification.ExpectExitCode > 255 {
				return fmt.Errorf("ael: verification %q expectExitCode must be 0..255", verification.ID)
			}
		default:
			return fmt.Errorf("ael: verification %q has unsupported kind %q", verification.ID, verification.Kind)
		}
	}
	return nil
}

func validateScope(scope Scope, components map[string]Component, where string) error {
	for _, id := range scope.Components {
		if _, ok := components[id]; !ok {
			return fmt.Errorf("ael: %s names undeclared component %q", where, id)
		}
	}
	return nil
}

// safeRelativePath refuses paths that escape the check root or name an
// absolute location. A declaration describes the repository, not the host.
func safeRelativePath(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("path is empty")
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") {
		return "", fmt.Errorf("path must be relative")
	}
	if len(trimmed) >= 2 && trimmed[1] == ':' {
		return "", fmt.Errorf("path must be relative")
	}
	cleaned := path.Clean(strings.ReplaceAll(trimmed, "\\", "/"))
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("path escapes the check root")
	}
	return cleaned, nil
}
