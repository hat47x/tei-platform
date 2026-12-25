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

// The closure states what the built executable does not depend on. A generated
// application that linked the module holding its generator could not run on a
// Host that does not have that checkout, so the artifact carries the question
// and its answer instead of leaving a reader to assume it.
//
// This is the honest half: a standard-library application states an empty
// dependency list and that the check ran. "No dependency" and "not checked" are
// different claims, and Checked tells them apart.
func TestTheClosureRecordsTheArtifactIsIndependentOfTheGenerator(t *testing.T) {
	files := map[string]string{
		"main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }\n",
	}
	dir := writeModule(t, goMod, files)
	binary := buildTestBinary(t, dir)

	closure, err := buildclosure.Observe(buildclosure.Options{
		Dir:                 dir,
		Target:              record.TargetPin{Language: "go", Package: "main"},
		Sources:             sourceContents(files),
		Toolchain:           toolchain(t),
		Binary:              binary,
		IndependentOfModule: "tei",
	})
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if err := closure.Validate(); err != nil {
		t.Fatalf("the recorded independence does not validate: %v", err)
	}
	got := closure.Independence
	if !got.Checked {
		t.Fatal("the closure does not state that it read the executable's build info")
	}
	if got.GeneratorModule != "tei" {
		t.Fatalf("generatorModule=%q, want %q", got.GeneratorModule, "tei")
	}
	if got.DependsOnGeneratorModule {
		t.Fatalf("a standard-library application states a dependency on tei: %+v", got)
	}
	if len(got.Dependencies) != 0 {
		t.Fatalf("a standard-library application states dependencies: %v", got.Dependencies)
	}
}

// The independence question has two refusals and they cover each other. A
// generated application could only link the module named `tei` by declaring a
// `replace` for it (a VCS-less module path has no version to require), and a
// module file that declares a replacement is refused before the binary is read.
// If build info ever did name the module, the independence check refuses it too.
// This test fixes both halves so neither can be removed unnoticed.
func TestAnArtifactCannotBothBeRecordedAndLinkTheGenerator(t *testing.T) {
	// Half one: a module file that would make the link possible is refused.
	dir := writeModule(t, "module example.com/app\n\ngo 1.23\n\nrequire tei v0.0.0\n\nreplace tei => ../generator\n", map[string]string{
		"main.go": "package main\n\nimport _ \"tei/generator\"\n\nfunc main() {}\n",
	})
	_, err := buildclosure.Observe(buildclosure.Options{
		Dir:                 dir,
		Target:              record.TargetPin{Language: "go", Package: "main"},
		Sources:             sourceContents(map[string]string{"main.go": "package main\n\nimport _ \"tei/generator\"\n\nfunc main() {}\n"}),
		Toolchain:           toolchain(t),
		IndependentOfModule: "tei",
	})
	if err == nil {
		t.Fatal("a module file that declares a replacement for the generator module was accepted")
	}
	if !strings.Contains(err.Error(), "replace") {
		t.Fatalf("the refusal does not name the replacement it does not read: %v", err)
	}

	// Half two: if the executable's build info names the module anyway, the
	// independence check refuses the closure. Links() is what the check reads,
	// so its three states are fixed here.
	for _, tc := range []struct {
		name    string
		record  buildclosure.Independence
		depends bool
		known   bool
	}{
		{"states a link", buildclosure.Independence{GeneratorModule: "tei", Checked: true, DependsOnGeneratorModule: true}, true, true},
		{"states no link", buildclosure.Independence{GeneratorModule: "tei", Checked: true}, false, true},
		{"asks nothing", buildclosure.Independence{Checked: true}, false, false},
		{"does not check", buildclosure.Independence{GeneratorModule: "tei"}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			depends, known := tc.record.Links()
			if depends != tc.depends || known != tc.known {
				t.Fatalf("Links()=(%t,%t), want (%t,%t): %+v", depends, known, tc.depends, tc.known, tc.record)
			}
		})
	}
}

// A closure with no executable does not claim to have checked anything: the
// independence question is about bytes that were built.
func TestAClosureWithoutAnExecutableDoesNotClaimIndependence(t *testing.T) {
	files := map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
	}
	dir := writeModule(t, goMod, files)
	closure, err := buildclosure.Observe(buildclosure.Options{
		Dir:       dir,
		Target:    record.TargetPin{Language: "go", Package: "main"},
		Sources:   sourceContents(files),
		Toolchain: toolchain(t),
	})
	if err != nil {
		t.Fatalf("Observe: %v", err)
	}
	if closure.Independence.Checked {
		t.Fatalf("a closure without an executable states that it checked the build info: %+v", closure.Independence)
	}
}

func buildTestBinary(t *testing.T, dir string) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-trimpath", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Logf("build: %v\n%s", err, output)
		return ""
	}
	return binary
}

func sourceContents(files map[string]string) []record.FileContent {
	out := make([]record.FileContent, 0, len(files))
	for name, content := range files {
		out = append(out, record.FileContent{Path: name, Content: []byte(content)})
	}
	return out
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
