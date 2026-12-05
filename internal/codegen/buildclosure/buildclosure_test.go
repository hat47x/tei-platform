package buildclosure_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/record"
)

// writeModule writes a module and a set of files into a new directory.
func writeModule(t *testing.T, goMod string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{"go.mod": goMod}
	for name, content := range files {
		all[name] = content
	}
	for name, content := range all {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// toolchain reports the Go toolchain and the digest of its driver.
func toolchain(t *testing.T) buildclosure.Toolchain {
	t.Helper()
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is not available")
	}
	abs, err := filepath.Abs(goExe)
	if err != nil {
		t.Fatal(err)
	}
	driver, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(goExe, "env", "GOVERSION").Output()
	if err != nil {
		t.Fatal(err)
	}
	return buildclosure.Toolchain{
		Version:      strings.TrimSpace(string(out)),
		DriverDigest: record.Fingerprint(driver),
		GOOS:         runtime.GOOS,
		GOARCH:       runtime.GOARCH,
	}
}

const goMod = "module example.com/generated-app\n\ngo 1.23\n"

// A generated application with no third-party requirement has a closure that
// names its toolchain, module, sources and the binary it produced, and says
// explicitly what it does not fix.
func TestClosureNamesTheBuildOfAGeneratedApplication(t *testing.T) {
	files := map[string]string{
		"main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }\n",
	}
	dir := writeModule(t, goMod, files)
	sources := make([]record.FileContent, 0, len(files))
	for name, content := range files {
		sources = append(sources, record.FileContent{Path: name, Content: []byte(content)})
	}
	tc := toolchain(t)
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}

	closure, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    record.TargetPin{Language: "go", Package: "main"},
		Sources:   sources,
		Toolchain: tc,
		Binary:    binary,
	})
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if err := closure.Validate(); err != nil {
		t.Fatal(err)
	}
	if closure.Module.Path != "example.com/generated-app" || closure.Module.GoVersion != "1.23" {
		t.Fatalf("module %+v", closure.Module)
	}
	if closure.Toolchain != tc {
		t.Fatalf("toolchain %+v, want %+v", closure.Toolchain, tc)
	}
	if len(closure.Sources) != 1 || closure.Sources[0].Path != "main.go" {
		t.Fatalf("sources %+v", closure.Sources)
	}
	if len(closure.Requirements) != 0 {
		t.Fatalf("requirements %+v", closure.Requirements)
	}
	if closure.Binary == "" {
		t.Fatal("the closure did not name the built binary")
	}
	if closure.StandardLibrary != buildclosure.StandardLibraryNotFixed {
		t.Fatalf("standard library statement %q", closure.StandardLibrary)
	}
	raw, err := closure.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"schema":"tei.codegen.build-closure/draft.1"`) {
		t.Fatalf("closure bytes: %s", raw)
	}

	// The built application still contains the first message. Editing its
	// Source afterward must not attach the new bytes to that executable.
	changed := strings.Replace(files["main.go"], "hi", "changed", 1)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = buildclosure.Observe(buildclosure.Options{
		Dir: dir, Target: closure.Target, Sources: sources, Toolchain: tc, Binary: binary,
	})
	if err == nil || !strings.Contains(err.Error(), "main.go") {
		t.Fatalf("an edited Source was associated with the previously built executable: %v", err)
	}
}

// A module that requires a third-party module is refused: this record does not
// verify a module graph, so it must not report the closure as complete.
func TestAClosureWithARequirementIsRefused(t *testing.T) {
	const withRequirement = "module example.com/generated-app\n\ngo 1.23\n\nrequire example.com/dep v1.2.3\n"
	dir := writeModule(t, withRequirement, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	_, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    record.TargetPin{Language: "go", Package: "main"},
		Sources:   []record.FileContent{{Path: "main.go", Content: []byte("package main\n")}},
		Toolchain: toolchain(t),
	})
	if err == nil || !strings.Contains(err.Error(), "module graph") {
		t.Fatalf("a module requirement was accepted: %v", err)
	}
}

// A module file this package does not read must be refused, not guessed at.
func TestAModuleFileThatIsNotUnderstoodIsRefused(t *testing.T) {
	for _, goMod := range []string{
		"module example.com/app\n\ngo 1.23\n\ntoolchain go1.24.0\n",
		"module example.com/app\n\ngo 1.23\n\nrequire (\n\texample.com/dep v1.0.0\n)\n",
		"module example.com/app\n\ngo 1.23\n\nreplace example.com/a => ../a\n",
		"module example.com/app\n",
		"go 1.23\n",
		"module example.com/app\n\ngo 1.23\n\nsomething unexpected\n",
	} {
		t.Run(goMod, func(t *testing.T) {
			dir := writeModule(t, goMod, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
			_, err := buildclosure.Observe(buildclosure.Options{
				Dir:       dir,
				Target:    record.TargetPin{Language: "go", Package: "main"},
				Sources:   []record.FileContent{{Path: "main.go", Content: []byte("package main\n")}},
				Toolchain: toolchain(t),
			})
			if err == nil {
				t.Fatalf("a module file this package does not read was accepted: %q", goMod)
			}
		})
	}
}

// A declared source that does not exist on disk is a refusal: the closure would
// otherwise name a file the build could not have read.
func TestAMissingSourceIsRefused(t *testing.T) {
	dir := writeModule(t, goMod, map[string]string{"main.go": "package main\n\nfunc main() {}\n"})
	_, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    record.TargetPin{Language: "go", Package: "main"},
		Sources:   []record.FileContent{{Path: "absent.go", Content: []byte("package main\n")}},
		Toolchain: toolchain(t),
	})
	if err == nil || !strings.Contains(err.Error(), "absent.go") {
		t.Fatalf("a missing source was accepted: %v", err)
	}
}

// A binary built for another module, platform or toolchain than the closure
// records must be refused: the closure would then describe a build that did not
// produce the executable.
func TestABinaryFromAnotherBuildIsRefused(t *testing.T) {
	files := map[string]string{"main.go": "package main\n\nfunc main() {}\n"}
	dir := writeModule(t, goMod, files)
	tc := toolchain(t)
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	sources := []record.FileContent{{Path: "main.go", Content: []byte(files["main.go"])}}
	for _, trial := range []struct {
		why       string
		mutate    func(*buildclosure.Toolchain)
		wantError string
	}{
		{"another toolchain", func(tc *buildclosure.Toolchain) { tc.Version = "go1.0.0" }, "built by"},
		{"another OS", func(tc *buildclosure.Toolchain) { tc.GOOS = "plan9" }, "targets"},
	} {
		t.Run(trial.why, func(t *testing.T) {
			changed := tc
			trial.mutate(&changed)
			_, err := buildclosure.Observe(buildclosure.Options{
				Dir: dir, Target: record.TargetPin{Language: "go", Package: "main"},
				Sources: sources, Toolchain: changed, Binary: binary,
			})
			if err == nil || !strings.Contains(err.Error(), trial.wantError) {
				t.Fatalf("%s was accepted: %v", trial.why, err)
			}
		})
	}
}

// A closure that does not state what it leaves unfixed is refused: a reader
// must not take it for a hermetic build.
func TestAClosureMustStateWhatItDoesNotFix(t *testing.T) {
	c := buildclosure.Closure{}
	if err := c.Validate(); err == nil {
		t.Fatal("an empty closure validated")
	}
	good := buildclosure.Closure{
		Schema:          buildclosure.Schema,
		Target:          record.TargetPin{Language: "go", Package: "main"},
		Toolchain:       buildclosure.Toolchain{Version: "go1.27.0", DriverDigest: "sha256:" + strings.Repeat("a", 64), GOOS: "linux", GOARCH: "amd64"},
		Module:          buildclosure.Module{Path: "example.com/app", Digest: "sha256:" + strings.Repeat("b", 64), GoVersion: "1.23"},
		Sources:         []buildclosure.Source{{Path: "main.go", SHA256: strings.Repeat("c", 64)}},
		Requirements:    []buildclosure.Requirement{},
		StandardLibrary: buildclosure.StandardLibraryNotFixed,
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("a well-formed closure did not validate: %v", err)
	}
	good.StandardLibrary = ""
	if err := good.Validate(); err == nil {
		t.Fatal("a closure that states nothing about the standard library validated")
	}
}
