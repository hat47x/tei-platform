// Package buildclosure records the dependency closure of one generated target
// application (#1121, #5774).
//
// A generated application is not only its own files. It is also the toolchain
// that built it, the module file that gave it a module path, and whatever the
// build actually consulted. This package names those and fixes the identity of
// each one, so a later reader can tell whether a binary was built from the
// closure it claims.
//
// It is deliberately narrow: it describes a Go target built from a set of
// generated source files with no third-party module requirements. A closure
// with a dependency this package cannot account for is refused rather than
// reported as complete, because an incomplete closure that reads as complete is
// worse than no record.
package buildclosure

import (
	"bytes"
	"debug/buildinfo"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/codegen/record"
)

// Schema is the schema identifier of Closure.
const Schema = "tei.codegen.build-closure/draft.1"

// Closure is the dependency closure of one generated Go target.
type Closure struct {
	Schema string `json:"schema"`
	// Target names the language and package, as the input record does.
	Target record.TargetPin `json:"target"`
	// Toolchain is the Go toolchain that built the target. Version is the
	// version the driver reports; DriverDigest is the digest of the driver
	// executable itself. Neither states anything about the standard library's
	// contents beyond the version.
	Toolchain Toolchain `json:"toolchain"`
	// Module is the module file the build used. A generated application is
	// built in a module the receiving project supplies, so its digest is part
	// of the closure and not an assumption.
	Module Module `json:"module"`
	// Sources are the generated files supplied by the caller whose bytes
	// matched the build directory at observation time, sorted by path.
	// This does not enumerate the files the toolchain opened.
	Sources []Source `json:"sources"`
	// Requirements are the module requirements the build declared. An empty
	// list means the module required nothing, which is what a standard-library
	// only build must show. It is not the same as "not checked".
	Requirements []Requirement `json:"requirements"`
	// Modules is the verified module graph when the build required modules.
	// The hashes are go.sum's, and go mod download（必要 module のみ） is what checked the cached
	// modules against them. A closure with requirements records this list; a
	// standard-library only build leaves it out.
	Modules []VerifiedModule `json:"modules,omitempty"`
	// ModuleVerification names how Modules was verified. It is empty exactly
	// when Modules is empty.
	ModuleVerification string `json:"moduleVerification,omitempty"`
	// Binary is the digest of the executable the closure produced, when the
	// caller built one.
	Binary string `json:"binary,omitempty"`
	// StandardLibrary is what this record does not fix: the contents of the
	// standard library beyond its version, the compiler's internal tools, and
	// the environment. The field is written rather than left implicit so a
	// reader does not mistake the closure for a hermetic build.
	StandardLibrary string `json:"standardLibraryNotFixed"`
	// Independence states what the executable does not depend on: the modules
	// its build info names and whether one of them is the module the caller
	// asked it to be independent of. It is filled when a binary was built.
	Independence Independence `json:"independence"`
}

// Toolchain names the Go toolchain.
type Toolchain struct {
	// Version is what the driver reports, such as "go1.27.0".
	Version string `json:"version"`
	// DriverDigest is the digest of the driver executable.
	DriverDigest string `json:"driverDigest"`
	// GOOS and GOARCH are the target platform.
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
}

// Module is the module file of the build.
type Module struct {
	// Path is the module path, the module file's content and the build's
	// identity.
	Path string `json:"path"`
	// Digest covers the exact module file bytes.
	Digest string `json:"digest"`
	// GoVersion is the `go` directive the module declares.
	GoVersion string `json:"goVersion"`
}

// Source is one file the build read.
type Source struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// Requirement is one module requirement the build declared.
type Requirement struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// StandardLibraryNotFixed is the text Closure.StandardLibrary carries.
const StandardLibraryNotFixed = "the Go standard library beyond its reported version, the compiler's internal tools and the build environment are not fixed by this record"

// Independence states what the built executable does not depend on. It is
// written into the closure so the artifact states its own independence instead
// of leaving a caller to assume it: a generated application that linked the
// program that generated it could not run on a Host that does not hold that
// program's checkout.
type Independence struct {
	// GeneratorModule is the module the caller asked the executable to be
	// independent of. An empty value means the caller named none, and Checked
	// is false: the record states that it did not look.
	GeneratorModule string `json:"generatorModule"`
	// Checked is true when the executable's build info could be read.
	Checked bool `json:"checked"`
	// DependsOnGeneratorModule is true when the executable's build info names
	// GeneratorModule among its modules. It is only meaningful when Checked is
	// true and GeneratorModule is not empty.
	DependsOnGeneratorModule bool `json:"dependsOnGeneratorModule"`
	// Dependencies lists the module paths the executable's build info names,
	// sorted. An empty list is what a standard-library-only build shows; it
	// does not mean the check was skipped, which Checked says.
	Dependencies []string `json:"dependencies"`
}

// Links reports whether the executable depends on the module the caller named,
// and whether that question could be answered at all.
func (i Independence) Links() (depends, known bool) {
	return i.DependsOnGeneratorModule, i.Checked && i.GeneratorModule != ""
}

// Options are the facts a caller observes and hands in.
type Options struct {
	// Dir is the directory the build ran in. It must hold the module file and
	// the sources.
	Dir string
	// Target is the language and package the sources declare.
	Target record.TargetPin
	// Sources are the expected generated files, relative to Dir, with the
	// exact contents the caller provided to the build.
	Sources []record.FileContent
	// Toolchain is the toolchain the caller pinned before building.
	Toolchain Toolchain
	// Binary is the path of the built executable, when one was built. It is
	// read for its build info and its digest.
	Binary string
	// VerifyModules makes Observe verify a module graph that requirements
	// name, instead of refusing it: go mod download（必要 module のみ） is run offline against the
	// module cache the build used, and go list -m all names the graph. A
	// caller that leaves it false keeps the narrower contract of a
	// standard-library only closure.
	VerifyModules bool
	// GoExecutable names the go command used for the module verification.
	// Empty means "go" from the environment.
	GoExecutable string
	// IndependentOfModule is the module path the caller wants the executable
	// to be independent of: the module that holds the generator. When it is
	// set, Observe reads the executable's build info and states whether the
	// executable links that module. An empty value records that the caller
	// asked no such question.
	IndependentOfModule string
}

// Observe builds the closure of one target from the files on disk and checks
// that the toolchain and module agree with what the caller declared.
//
// It refuses when:
//
//   - the module declares a requirement, because this package does not verify
//     a module graph's contents and a closure it cannot account for must not
//     read as complete;
//   - a named source is missing or its current bytes differ from what the
//     caller provided to the build;
//   - the binary's build info names a different toolchain, platform or module
//     than the closure records.
func Observe(opts Options) (Closure, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return Closure{}, fmt.Errorf("build closure needs the directory the build ran in")
	}
	moduleRaw, err := os.ReadFile(filepath.Join(opts.Dir, "go.mod"))
	if err != nil {
		return Closure{}, fmt.Errorf("read the module file: %w", err)
	}
	modulePath, goVersion, requirements, err := parseModule(moduleRaw, opts.Target.Package)
	if err != nil {
		return Closure{}, err
	}
	var modules []VerifiedModule
	if len(requirements) != 0 {
		if !opts.VerifyModules {
			return Closure{}, fmt.Errorf("build closure refuses a module that requires %d module(s) (%s): this record does not verify a module graph",
				len(requirements), requirementNames(requirements))
		}
		var err error
		if opts.Binary != "" {
			// The executable's own build info names the modules the build
			// linked; reading it avoids loading the receiving module's whole
			// requirement graph, which can name modules no package imported.
			modules, err = modulesFromBinary(opts.Binary, filepath.Join(opts.Dir, "go.sum"))
		} else {
			modules, err = verifyModuleGraph(opts.Dir, opts.GoExecutable)
		}
		if err != nil {
			return Closure{}, fmt.Errorf("verify the module graph: %w", err)
		}
	}
	sources := append([]Source(nil), nil...)
	for _, file := range opts.Sources {
		content, err := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(file.Path)))
		if err != nil {
			return Closure{}, fmt.Errorf("read source %s: %w", file.Path, err)
		}
		if !bytes.Equal(content, file.Content) {
			return Closure{}, fmt.Errorf("source %s differs from the bytes supplied to the build", file.Path)
		}
		sources = append(sources, Source{Path: file.Path, SHA256: record.DigestHex(content)})
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Path < sources[j].Path })
	if len(sources) == 0 {
		return Closure{}, fmt.Errorf("build closure has no source to name")
	}
	closure := Closure{
		Schema:          Schema,
		Target:          opts.Target,
		Toolchain:       opts.Toolchain,
		Module:          Module{Path: modulePath, Digest: record.Fingerprint(moduleRaw), GoVersion: goVersion},
		Sources:         sources,
		Requirements:    append([]Requirement{}, requirements...),
		StandardLibrary: StandardLibraryNotFixed,
	}
	if len(modules) != 0 {
		closure.Modules = modules
		verification := ModulesVerification
		if opts.Binary == "" {
			verification = ModulesVerificationGraph
		}
		closure.ModuleVerification = fmt.Sprintf("%s: %d module(s)", verification, len(modules))
	}
	if err := closure.Validate(); err != nil {
		return Closure{}, err
	}
	if opts.Binary != "" {
		if err := observeBinary(&closure, opts.Binary, opts.IndependentOfModule); err != nil {
			return Closure{}, err
		}
	}
	return closure, nil
}

// observeBinary reads the built executable and checks it against the closure.
// It also records which modules the executable states, so the closure can say
// whether the artifact depends on the module that generated it.
func observeBinary(closure *Closure, path, independentOf string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read the built binary: %w", err)
	}
	info, err := buildinfo.Read(bytesReader(raw))
	if err != nil {
		return fmt.Errorf("read the built binary's build info: %w", err)
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	switch {
	case info.Path != closure.Module.Path:
		return fmt.Errorf("the binary was built as module %q, the closure records %q", info.Path, closure.Module.Path)
	case info.GoVersion != closure.Toolchain.Version:
		return fmt.Errorf("the binary was built by %q, the closure pins %q", info.GoVersion, closure.Toolchain.Version)
	case settings["GOOS"] != closure.Toolchain.GOOS:
		return fmt.Errorf("the binary targets %q, the closure records %q", settings["GOOS"], closure.Toolchain.GOOS)
	case settings["GOARCH"] != closure.Toolchain.GOARCH:
		return fmt.Errorf("the binary targets %q, the closure records %q", settings["GOARCH"], closure.Toolchain.GOARCH)
	}
	closure.Binary = record.Fingerprint(raw)
	// Record what the executable does not depend on. A generated application
	// that linked the module holding its generator could not run on a Host
	// that does not have that module, so the artifact states the question and
	// its answer instead of leaving a reader to assume it.
	dependencies := make([]string, 0, len(info.Deps))
	for _, dep := range info.Deps {
		dependencies = append(dependencies, dep.Path)
	}
	sort.Strings(dependencies)
	independence := Independence{Dependencies: dependencies, Checked: true}
	if independentOf != "" {
		independence.GeneratorModule = independentOf
		for _, path := range dependencies {
			if path == independentOf {
				independence.DependsOnGeneratorModule = true
			}
		}
	}
	closure.Independence = independence
	// A caller that asked the executable to be independent of the module that
	// generated it gets a refusal, not a record: an artifact that linked that
	// module could not run on a Host without it, and reporting it as a closure
	// would state the opposite of what the caller required.
	if depends, known := independence.Links(); known && depends {
		return fmt.Errorf("the built executable links %s, the module that generated it: the artifact is not independent of the generator",
			independence.GeneratorModule)
	}
	return nil
}

// Validate reports the first way c breaks the closure schema, or nil.
func (c Closure) Validate() error {
	switch {
	case c.Schema != Schema:
		return fmt.Errorf("closure schema %q, want %q", c.Schema, Schema)
	case c.Target.Language == "":
		return fmt.Errorf("closure has no target language")
	case c.Target.Package == "":
		return fmt.Errorf("closure has no target package")
	case c.Toolchain.Version == "":
		return fmt.Errorf("closure has no toolchain version")
	case c.Toolchain.DriverDigest == "":
		return fmt.Errorf("closure has no toolchain driver digest")
	case c.Toolchain.GOOS == "" || c.Toolchain.GOARCH == "":
		return fmt.Errorf("closure has no target platform")
	case c.Module.Path == "":
		return fmt.Errorf("closure has no module path")
	case c.Module.Digest == "":
		return fmt.Errorf("closure has no module digest")
	case len(c.Sources) == 0:
		return fmt.Errorf("closure has no source")
	case c.Requirements == nil:
		return fmt.Errorf("closure has no requirements list; a standard-library only build lists none")
	case len(c.Requirements) != 0 && len(c.Modules) == 0:
		return fmt.Errorf("closure names %d requirement(s) but no verified module graph", len(c.Requirements))
	case len(c.Modules) != 0 && c.ModuleVerification == "":
		return fmt.Errorf("closure names modules but not how they were verified")
	case len(c.Modules) == 0 && c.ModuleVerification != "":
		return fmt.Errorf("closure states module verification without a module graph")
	case c.StandardLibrary == "":
		return fmt.Errorf("closure does not state what it leaves unfixed")
	case c.Binary != "" && c.Binary[0] != 's':
		return fmt.Errorf("closure binary %q is not a fingerprint", c.Binary)
	// The independence fields must not claim more than they know: a dependency
	// list without the check, or a dependency on an unnamed module, would
	// describe a question that was never asked.
	case !c.Independence.Checked && len(c.Independence.Dependencies) != 0:
		return fmt.Errorf("closure lists executable dependencies without stating that it checked them")
	case c.Independence.DependsOnGeneratorModule && c.Independence.GeneratorModule == "":
		return fmt.Errorf("closure states a dependency on a generator module it does not name")
	}
	for i, module := range c.Modules {
		switch {
		case module.Path == "" || module.Version == "":
			return fmt.Errorf("closure module %d has no path or version", i)
		case module.Sum == "" && module.GoMod == "":
			return fmt.Errorf("closure module %s@%s states no hash", module.Path, module.Version)
		case i > 0 && moduleLess(c.Modules[i-1], module) == false:
			return fmt.Errorf("closure modules are not sorted by path and version with no repeats: %s@%s after %s@%s",
				module.Path, module.Version, c.Modules[i-1].Path, c.Modules[i-1].Version)
		}
	}
	for i, source := range c.Sources {
		switch {
		case source.Path == "":
			return fmt.Errorf("closure source %d has no path", i)
		case i > 0 && c.Sources[i-1].Path >= source.Path:
			return fmt.Errorf("closure sources are not sorted by path with no repeats: %s after %s", source.Path, c.Sources[i-1].Path)
		}
	}
	return nil
}

// Bytes returns the closure as JSON, after Validate accepts it.
func (c Closure) Bytes() ([]byte, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return jsonMarshal(c)
}

// moduleLess orders modules by path and then version.
func moduleLess(left, right VerifiedModule) bool {
	if left.Path != right.Path {
		return left.Path < right.Path
	}
	return left.Version < right.Version
}
