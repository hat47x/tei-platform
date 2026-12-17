package targetgen

import (
	"bytes"
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/record"
)

// Built is one target application built from a generation.
type Built struct {
	// Application is the generation the build consumed.
	Application Application
	// Binary is the executable's bytes.
	Binary []byte
	// BinaryDigest is the digest of Binary.
	BinaryDigest string
	// GoMod and GoSum are the module files observed after the build. GoSum
	// is nil for a standard-library-only application.
	GoMod []byte
	GoSum []byte
	// Closure is the dependency closure the build filled in: the toolchain,
	// module, sources and the binary's own build info.
	Closure buildclosure.Closure
	// Dir is the directory the build ran in. It is the caller's temporary
	// directory and may be removed once Built is returned.
	Dir string
}

// BuildOptions are the inputs of one build.
type BuildOptions struct {
	// Generation is the application to build. It must have been produced by
	// Generate from the same Workspace.
	Generation Application
	// Dir is where the module and the generated files are written. It is
	// created if it does not exist and must be empty, so a build never mixes
	// its inputs with an older generation's.
	Dir string
	// ModulePath is the module path the application is built as. It is the
	// receiving project's choice; the generated source does not name one.
	ModulePath string
	// GoVersion is the `go` directive of the module file. Empty means the
	// toolchain's own version.
	GoVersion string
}

// Build writes the generation into a module, builds it with the Go toolchain
// this process runs under, and returns the executable together with its build
// closure.
//
// The build is the ordinary `go build`: the generated source needs nothing but
// the standard library, and closing it that way is what makes the result a
// target application rather than a reference. Build does not add a dependency
// to make the build work. A generated reader names the driver module the
// repository states, and the closure verifies that graph against go.sum
// offline; a build that needs a module the closure cannot verify fails rather
// than being reported with an empty closure.
func Build(opts BuildOptions) (Built, error) {
	if len(opts.Generation.Files) == 0 {
		return Built{}, fmt.Errorf("build needs a generation with files")
	}
	if strings.TrimSpace(opts.Dir) == "" {
		return Built{}, fmt.Errorf("build needs a directory")
	}
	if strings.TrimSpace(opts.ModulePath) == "" {
		return Built{}, fmt.Errorf("build needs the module path the application is built as")
	}
	goExe, err := exec.LookPath("go")
	if err != nil {
		return Built{}, fmt.Errorf("the go command is not available: %w", err)
	}
	goExe, err = filepath.Abs(goExe)
	if err != nil {
		return Built{}, err
	}
	driver, err := os.ReadFile(goExe)
	if err != nil {
		return Built{}, fmt.Errorf("read the go driver: %w", err)
	}
	target, err := observeTarget(goExe)
	if err != nil {
		return Built{}, err
	}
	toolchain := buildclosure.Toolchain{
		Version:      target.GoVersion,
		DriverDigest: record.Fingerprint(driver),
		GOOS:         target.GOOS,
		GOARCH:       target.GOARCH,
	}
	goVersion := opts.GoVersion
	if goVersion == "" {
		goVersion = strings.TrimPrefix(target.GoVersion, "go")
	}
	dir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return Built{}, fmt.Errorf("resolve the build directory: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Built{}, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Built{}, err
	}
	if len(entries) != 0 {
		return Built{}, fmt.Errorf("build directory %s is not empty; a build writes its own module", dir)
	}
	goMod := fmt.Sprintf("module %s\n\ngo %s\n", opts.ModulePath, goVersion)
	if opts.Generation.Reader != nil {
		// A generated reader opens a PostgreSQL connection, so the module
		// needs the driver and everything the driver requires.
		//
		// The requirement set is taken from this repository's own go.mod
		// rather than resolved here: the repository already states the exact
		// graph it builds with, and resolving it again would need the network.
		// The build runs with GOPROXY=off so a build cannot fetch anything, so
		// a requirement the generated module does not already name is a hard
		// failure rather than a slow fetch.
		requirements, err := driverRequirements()
		if err != nil {
			return Built{}, err
		}
		goMod += requirements
		hashes, err := driverSumEntries()
		if err != nil {
			return Built{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, "go.sum"), []byte(hashes), 0o600); err != nil {
			return Built{}, err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		return Built{}, err
	}
	for _, file := range opts.Generation.Files {
		path := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Built{}, err
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			return Built{}, err
		}
	}
	binaryPath := filepath.Join(dir, "app")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}
	cmd := exec.Command(goExe, "build", "-trimpath", "-o", binaryPath, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := cmd.CombinedOutput(); err != nil {
		return Built{}, fmt.Errorf("build the target application: %w\n%s", err, output)
	}
	binary, err := os.ReadFile(binaryPath)
	if err != nil {
		return Built{}, err
	}
	// The build must be the one the closure records: read the binary's own
	// build info before claiming it is.
	info, err := buildinfo.Read(bytes.NewReader(binary))
	if err != nil {
		return Built{}, fmt.Errorf("read the built binary's build info: %w", err)
	}
	if info.Path != opts.ModulePath {
		return Built{}, fmt.Errorf("the built binary was built as module %q, not %q", info.Path, opts.ModulePath)
	}
	moduleRaw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return Built{}, fmt.Errorf("read the built module file: %w", err)
	}
	var sumRaw []byte
	if opts.Generation.Reader != nil {
		sumRaw, err = os.ReadFile(filepath.Join(dir, "go.sum"))
		if err != nil {
			return Built{}, fmt.Errorf("read the built module checksums: %w", err)
		}
	}
	closure, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    opts.Generation.Input.Target,
		Sources:   opts.Generation.Files,
		Toolchain: toolchain,
		Binary:    binaryPath,
		// A generated reader imports the driver module; the closure verifies
		// that graph against go.sum with go mod verify and names the modules
		// the build compiled. A standard-library application requires no
		// module and states that by listing none.
		VerifyModules: opts.Generation.Reader != nil,
		GoExecutable:  goExe,
		// The artifact must not link the module that generated it: a Host
		// without the TEI checkout could not run one that did. The closure
		// records the question and its answer, and the build refuses an
		// executable that links it.
		IndependentOfModule: GeneratorModule,
	})
	if err != nil {
		return Built{}, fmt.Errorf("record the build closure: %w", err)
	}
	return Built{
		Application:  opts.Generation,
		Binary:       binary,
		BinaryDigest: record.Fingerprint(binary),
		GoMod:        moduleRaw,
		GoSum:        sumRaw,
		Closure:      closure,
		Dir:          dir,
	}, nil
}

// goTarget is what the toolchain reports about the target it builds for.
type goTarget struct {
	GoVersion string
	GOOS      string
	GOARCH    string
}

// observeTarget asks the toolchain for the target it builds for, in the same
// closed environment the build uses.
func observeTarget(goExe string) (goTarget, error) {
	dir, err := os.MkdirTemp("", "tei-observe-target-*")
	if err != nil {
		return goTarget{}, tempDirRefusal("observe the target", err)
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command(goExe, "env", "GOVERSION", "GOOS", "GOARCH")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		return goTarget{}, fmt.Errorf("read the Go target: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		return goTarget{}, fmt.Errorf("Go target report has %d lines, want 3", len(lines))
	}
	target := goTarget{
		GoVersion: strings.TrimSpace(lines[0]),
		GOOS:      strings.TrimSpace(lines[1]),
		GOARCH:    strings.TrimSpace(lines[2]),
	}
	if target.GoVersion == "" || target.GOOS != runtime.GOOS || target.GOARCH != runtime.GOARCH {
		return goTarget{}, fmt.Errorf("the Go toolchain did not report the native target")
	}
	return target, nil
}

// pgxModule is the PostgreSQL driver requirement a generated reader needs.
// The version is the one this repository resolves: the generated application
// builds against the same driver TEI does.
const pgxModule = "github.com/jackc/pgx/v5 v5.9.2"

// driverSumEntries returns the go.sum lines a generated reader needs, copied
// from this repository's own go.sum.
//
// The lines are copied rather than restated: a hash written by hand would
// drift from the module the repository actually resolves, and a wrong hash
// stops the build instead of being noticed later.
func driverSumEntries() (string, error) {
	raw := moduleChecksums
	// The whole file is copied rather than a subset. `go mod tidy` resolves
	// the driver's complete module graph, including modules the driver only
	// needs for its own tests (a dependency's go.mod can require them), and a
	// subset leaves the tidy step looking for a module the sum does not cover.
	// With GOPROXY off — which the build uses so a build cannot fetch anything
	// — that is a hard failure.
	kept := strings.Split(raw, "\n")
	for i := range kept {
		kept[i] = strings.TrimSpace(kept[i])
	}
	if len(kept) == 0 || (len(kept) == 1 && kept[0] == "") {
		return "", fmt.Errorf("the repository go.sum carries no entries")
	}
	return strings.Join(kept, "\n") + "\n", nil
}

// flattenRequirements rewrites a go.mod whose requirements are a block into
// the single-line form, leaving everything else as it was.
//
// The build closure reads only single-line requirements and refuses a block
// rather than guessing at it. `go mod tidy` writes a block, so a generated
// application with a driver would otherwise build but never be recorded.
func flattenRequirements(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var out []string
	inBlock := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if inBlock {
			if trimmed == ")" {
				inBlock = false
				continue
			}
			if trimmed == "" {
				continue
			}
			// A block entry is "path version"; the single-line form is the
			// same text behind its own "require".
			// The single-line form drops the '// indirect' comment: the closure reads
			// '<path> <version>' and nothing after it.
			if marker := strings.Index(trimmed, "//"); marker >= 0 {
				trimmed = strings.TrimSpace(trimmed[:marker])
			}
			out = append(out, "require "+trimmed)
			continue
		}
		if strings.HasPrefix(trimmed, "require (") {
			inBlock = true
			continue
		}
		out = append(out, line)
	}
	if inBlock {
		return fmt.Errorf("module file %s has an unterminated require block", path)
	}
	// Collapse the blank lines a block removal can leave behind, and keep the
	// file ending in one newline.
	text := strings.Join(out, "\n")
	for strings.Contains(text, "\n\n\n") {
		text = strings.ReplaceAll(text, "\n\n\n", "\n\n")
	}
	text = strings.TrimRight(text, "\n") + "\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return err
	}
	return nil
}

// driverRequirements returns the require lines a generated reader needs,
// taken from this repository's own go.mod.
//
// The repository already states the exact module graph it builds with, so the
// generated module copies it instead of resolving one. It is stated as
// single-line requirements because the build closure reads only that form.
func driverRequirements() (string, error) {
	raw := moduleDefinition
	var lines []string
	inBlock := false
	for _, line := range strings.Split(raw, "\n") {
		text := strings.TrimSpace(line)
		if inBlock {
			if text == ")" {
				inBlock = false
				continue
			}
			if text == "" {
				continue
			}
			// The single-line form drops the "// indirect" comment: the
			// closure reads "<path> <version>" and nothing after it.
			if marker := strings.Index(text, "//"); marker >= 0 {
				text = strings.TrimSpace(text[:marker])
			}
			lines = append(lines, "require "+text)
			continue
		}
		if strings.HasPrefix(text, "require (") {
			inBlock = true
			continue
		}
		if strings.HasPrefix(text, "require ") {
			lines = append(lines, text)
		}
	}
	if len(lines) == 0 {
		return "", fmt.Errorf("the repository go.mod declares no requirement to copy")
	}
	sort.Strings(lines)
	return "\n" + strings.Join(lines, "\n") + "\n", nil
}
