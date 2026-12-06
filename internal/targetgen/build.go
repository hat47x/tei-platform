package targetgen

import (
	"bytes"
	"debug/buildinfo"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
// to make the build work; a build that needs one fails, and buildclosure
// refuses to record a closure it cannot account for.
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
	closure, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    record.TargetPin{Language: "go", Package: opts.Generation.Input.Target.Package},
		Sources:   opts.Generation.Files,
		Toolchain: toolchain,
		Binary:    binaryPath,
	})
	if err != nil {
		return Built{}, fmt.Errorf("record the build closure: %w", err)
	}
	return Built{
		Application:  opts.Generation,
		Binary:       binary,
		BinaryDigest: record.Fingerprint(binary),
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
		return goTarget{}, err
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
