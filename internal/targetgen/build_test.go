package targetgen_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The whole chain: a Workspace becomes generated source, the source is built
// into an executable, the build's closure is recorded, the generation and its
// closure are published together, and the executable answers from the Rules.
func TestWorkspaceBecomesABuiltApplicationWithAClosure(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	const modulePath = "example.com/generated-app"
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: modulePath,
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := built.Closure.Validate(); err != nil {
		t.Fatalf("closure: %v", err)
	}
	if built.BinaryDigest == "" || len(built.Binary) == 0 {
		t.Fatal("the build produced no binary")
	}
	if built.Closure.Module.Path != modulePath {
		t.Fatalf("closure module %q, want %q", built.Closure.Module.Path, modulePath)
	}
	// The artifact states what it does not depend on. A generated application
	// that linked the generator module could not run on a Host without the
	// TEI checkout, so the closure records the question and the answer
	// instead of leaving a reader to assume it. "No dependency" and "not
	// checked" are different claims, and Checked tells them apart.
	independence := built.Closure.Independence
	if !independence.Checked {
		t.Fatal("the build did not state that it read the executable's build info")
	}
	if independence.GeneratorModule != targetgen.GeneratorModule {
		t.Fatalf("generatorModule=%q, want %q", independence.GeneratorModule, targetgen.GeneratorModule)
	}
	if independence.DependsOnGeneratorModule {
		t.Fatalf("the generated application links the generator module: %+v", independence)
	}
	for _, dependency := range independence.Dependencies {
		if dependency == targetgen.GeneratorModule {
			t.Fatalf("the generated application states a dependency on %q: %v",
				targetgen.GeneratorModule, independence.Dependencies)
		}
	}
	if len(built.Closure.Requirements) != 0 {
		t.Fatalf("the generated application required modules: %+v", built.Closure.Requirements)
	}
	if built.Closure.Binary != built.BinaryDigest {
		t.Fatalf("closure binary %q, build digest %q", built.Closure.Binary, built.BinaryDigest)
	}
	// Every generated file the build read is named by the closure.
	named := map[string]bool{}
	for _, source := range built.Closure.Sources {
		named[source.Path] = true
	}
	for _, file := range app.Files {
		if !named[file.Path] {
			t.Fatalf("the closure does not name %s, which the build read", file.Path)
		}
	}

	// Publishing the generation and its closure together is one directory.
	outDir := filepath.Join(t.TempDir(), "published")
	closureRaw, err := built.Closure.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	opts := targetgen.PublicationOptions{
		Closure: &built.Closure,
		Binary:  built.Binary,
		GoMod:   built.GoMod,
		GoSum:   built.GoSum,
	}
	outcome, err := app.PublishWithOptions(outDir, opts)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !outcome.Diff.Empty() {
		t.Fatalf("a first publish reported a change: %+v", outcome.Diff)
	}
	if _, err := os.Stat(filepath.Join(outDir, "build-closure.json")); err != nil {
		t.Fatalf("the closure was not published: %v", err)
	}
	// The published closure is the one the build observed, byte for byte.
	publishedRaw, err := os.ReadFile(filepath.Join(outDir, "build-closure.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(publishedRaw)) != string(closureRaw) {
		t.Fatal("the published closure differs from the built one")
	}

	// The module is observed from the build directory, not reconstructed
	// by the publisher or the test.
	modulePathOnDisk := filepath.Join(built.Dir, "go.mod")
	observed, err := os.ReadFile(modulePathOnDisk)
	if err != nil {
		t.Fatal(err)
	}
	publishedModule := filepath.Join(outDir, "go.mod")
	read := func(path string) []byte {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if !bytes.Equal(read(publishedModule), observed) {
		t.Fatal("published module differs from build directory")
	}
	manifestPath := filepath.Join(outDir, "codegen-manifest.json")
	for _, atomic := range []bool{false, true} {
		opts.Atomic = atomic
		// A module already owned by the manifest can be published again.
		if _, err := app.PublishWithOptions(outDir, opts); err != nil {
			t.Fatalf("republish (atomic=%v): %v", atomic, err)
		}
		before := read(manifestPath)
		// Plan and publish must both refuse an executable that the supplied
		// closure does not identify, even on explicit replacement.
		noDigest := built.Closure
		noDigest.Binary = ""
		truncated, unpinned := opts, opts
		truncated.Binary = built.Binary[:len(built.Binary)-1]
		unpinned.Closure = &noDigest
		for _, tc := range []struct {
			opts targetgen.PublicationOptions
			want string
		}{
			{truncated, "executable does not match the build closure"},
			{unpinned, "build closure does not identify the published executable"},
		} {
			tc.opts.Replace = true
			if _, err := app.PlanWithOptions(outDir, tc.opts); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("plan (atomic=%v): got %v, want %q", atomic, err, tc.want)
			}
			if _, err := app.PublishWithOptions(outDir, tc.opts); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("publish (atomic=%v): got %v, want %q", atomic, err, tc.want)
			}
			if !bytes.Equal(read(filepath.Join(outDir, targetgen.BinaryName)), built.Binary) ||
				!bytes.Equal(read(manifestPath), before) {
				t.Fatal("rejected publication changed the previous executable or manifest")
			}
		}
		// Even explicit replacement must not publish a module that disagrees
		// with the closure of the binary.
		bad := opts
		bad.Replace = true
		bad.GoMod = append(bytes.Clone(observed), []byte("\n// changed after build\n")...)
		if _, err := app.PublishWithOptions(outDir, bad); err == nil ||
			!strings.Contains(err.Error(), "go.mod does not match the build closure") {
			t.Fatalf("accepted mismatched module (atomic=%v): %v", atomic, err)
		}
		if !bytes.Equal(read(publishedModule), observed) ||
			!bytes.Equal(read(manifestPath), before) {
			t.Fatal("rejected publication changed the previous module or manifest")
		}
	}

	// Ordinary source-only publication deliberately retains retired files.
	// Once the module is no longer listed, a build must not take it back
	// implicitly, even if the earlier generation wrote those same bytes.
	if _, err := app.PublishWithOptions(outDir, targetgen.PublicationOptions{}); err != nil {
		t.Fatal(err)
	}
	before := read(manifestPath)
	if !bytes.Equal(read(publishedModule), observed) {
		t.Fatal("ordinary source-only publication removed the retired module")
	}
	opts.Atomic = false
	opts.Replace = true
	if _, err := app.PublishWithOptions(outDir, opts); err == nil ||
		!strings.Contains(err.Error(), "unmanaged go.mod") {
		t.Fatalf("retired module was silently taken back: %v", err)
	}
	if !bytes.Equal(read(publishedModule), observed) ||
		!bytes.Equal(read(manifestPath), before) {
		t.Fatal("refusal changed the previous publication")
	}

	// The executable answers from the Rules it was generated from.
	binaryPath := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binaryPath += ".exe"
	}
	if err := os.WriteFile(binaryPath, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	row := map[string]any{
		"sales.order_line.quantity":     "5",
		"sales.order_line.max_quantity": "10",
	}
	recordPath := filepath.Join(t.TempDir(), "record.json")
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binaryPath, recordPath)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run the built application: %v\n%s", err, output)
	}
	want := "sales.order_line.quantity_within_limit:satisfied\nsales.order_line.quantity_within_limit_strict:satisfied\n"
	if string(output) != want {
		t.Fatalf("the built application answered %q, want %q", output, want)
	}
}

// Building into a directory that already holds files must be refused: the
// build writes its own module and must not mix with an older generation.
func TestBuildRefusesANonEmptyDirectory(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "old.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: dir, ModulePath: "example.com/app",
	})
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("a non-empty build directory was accepted: %v", err)
	}
}

// A generation with no files cannot be built, and a build without a module
// path has nothing to be built as.
func TestBuildRefusesIncompleteInputs(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app, Dir: t.TempDir(),
	}); err == nil {
		t.Fatal("a build without a module path was accepted")
	}
	if _, err := targetgen.Build(targetgen.BuildOptions{
		Generation: targetgen.Application{}, Dir: t.TempDir(), ModulePath: "example.com/app",
	}); err == nil {
		t.Fatal("a build of an empty generation was accepted")
	}
}
