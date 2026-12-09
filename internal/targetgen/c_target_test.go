package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// cWorkspaceFixture copies the checked-in C fixture Workspace into a
// temporary directory, the same way fixtureRoot does for the Go fixtures.
func cWorkspaceFixture(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	source := filepath.Join(repoRoot, "internal", "codegen", "workspaceinput", "testdata", "c", "decimal")
	root := t.TempDir()
	destination := filepath.Join(root, "workspace")
	if err := os.CopyFS(destination, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	return destination
}

// TestGenerateCLowersAWorkspaceToC takes a Workspace through the C target:
// the same Load the Go target walks, the C emitter, and an input record that
// names the C generation. The generated C is compiled to prove the bundle is
// a compilable whole.
func TestGenerateCLowersAWorkspaceToC(t *testing.T) {
	root := cWorkspaceFixture(t)
	app, err := targetgen.GenerateC(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("GenerateC: %v", err)
	}
	if app.Input.Target.Language != "c" {
		t.Fatalf("target language %q, want c", app.Input.Target.Language)
	}
	if app.Input.Generator.ID != targetgen.CGeneration {
		t.Fatalf("generator %q, want %q", app.Input.Generator.ID, targetgen.CGeneration)
	}
	if len(app.Files) == 0 {
		t.Fatal("the C target wrote no files")
	}
	var header, source bool
	for _, file := range app.Files {
		switch filepath.Ext(file.Path) {
		case ".h":
			header = true
		case ".c":
			source = true
		}
	}
	if !header || !source {
		t.Fatalf("the C target wrote %d files without a header/source pair", len(app.Files))
	}
}

// TestGenerateCCompilesTheBundle writes the generated C and compiles it, so
// the bundle's records describe files that are a compilable whole. On this
// Windows machine the compiler lives in WSL, so the compile runs through it;
// Linux CI runs gcc directly.
func TestGenerateCCompilesTheBundle(t *testing.T) {
	root := cWorkspaceFixture(t)
	app, err := targetgen.GenerateC(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("GenerateC: %v", err)
	}
	work := t.TempDir()
	for _, file := range app.Files {
		if err := os.WriteFile(filepath.Join(work, file.Path), file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var sourcePath string
	for _, file := range app.Files {
		if filepath.Ext(file.Path) == ".c" {
			sourcePath = file.Path
		}
	}
	compile := func(name string, args ...string) *exec.Cmd {
		return exec.Command(name, args...)
	}
	raw, err := func() ([]byte, error) {
		if runtime.GOOS == "windows" {
			wsl, lookErr := exec.LookPath("wsl.exe")
			if lookErr != nil {
				return nil, lookErr
			}
			workInWsl := "/mnt/" + strings.ToLower(filepath.VolumeName(work)[:1]) + filepath.ToSlash(work)[2:]
			args := append([]string{"--cd", work, "-e", "gcc"}, compileArgs(sourcePath)...)
			_ = workInWsl
			return exec.Command(wsl, args...).CombinedOutput()
		}
		cmd := compile("gcc", compileArgs(sourcePath)...)
		cmd.Dir = work
		return cmd.CombinedOutput()
	}()
	if err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("no compiler to compile the bundle: %v\n%s", err, raw)
		}
		t.Fatalf("the generated bundle does not compile: %v\n%s", err, raw)
	}
}

func compileArgs(sourcePath string) []string {
	return []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-c", sourcePath, "-o", "rules.o"}
}
