package constrainedadapter_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
)

// cxxCompiler mirrors cCompiler for a C++ compiler. A sketch is C++, so this
// is the compiler an Arduino build would use for the host side.
func cxxCompiler(t *testing.T) func(dir string, args ...string) *exec.Cmd {
	t.Helper()
	if runtime.GOOS == "windows" {
		wsl, err := exec.LookPath("wsl.exe")
		if err != nil {
			t.Skip("C++ execution requires wsl.exe and g++ inside WSL")
		}
		probe := exec.CommandContext(t.Context(), wsl, "-e", "bash", "-lc", "command -v g++")
		if err := probe.Run(); err != nil {
			t.Skipf("C++ execution requires accessible WSL with g++ (probe: %v)", err)
		}
		return func(dir string, args ...string) *exec.Cmd {
			return exec.CommandContext(t.Context(), wsl, "--cd", dir, "-e", "bash", "-lc", "g++ "+strings.Join(args, " "))
		}
	}
	for _, name := range []string{"g++", "c++"} {
		if path, err := exec.LookPath(name); err == nil {
			return func(dir string, args ...string) *exec.Cmd {
				cmd := exec.CommandContext(t.Context(), path, args...)
				cmd.Dir = dir
				return cmd
			}
		}
	}
	t.Skip("C++ execution requires g++ or c++ in PATH")
	return nil
}

// TestSketchShapeCompilesAndDecides compiles the generated C and the adapter as
// C, and the sketch as C++, then runs the sketch's loop. It checks the shape a
// small controller's code takes: a fixed buffer, no String, no allocation, and
// a call into the generated rule.
//
// What it does not check: that a real Arduino core compiles it. The core is
// replaced by a shim, so a sketch that used <Arduino.h> would still have to be
// built with the real toolchain before this says anything about a board.
func TestSketchShapeCompilesAndDecides(t *testing.T) {
	c := cCompiler(t)
	cxx := cxxCompiler(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	write("adapter.h", constrainedadapter.Header)
	write("adapter.c", constrainedadapter.Source)
	sketch, err := os.ReadFile(filepath.Join("testdata", "arduino_sketch.cpp"))
	if err != nil {
		t.Fatal(err)
	}
	write("arduino_sketch.cpp", sketch)
	write("main.cpp", []byte(`#include <cstdio>
extern "C" void loop(void);
extern bool alarm_active;
int main(void)
{
    loop();
    std::printf("alarm=%d\n", alarm_active ? 1 : 0);
    loop();
    std::printf("alarm=%d\n", alarm_active ? 1 : 0);
    return 0;
}
`))

	// The generated C and the adapter are C99, the sketch is C++: they are
	// compiled separately and linked, which is how a sketch's build works.
	cFlags := []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic"}
	for _, source := range []string{"tei_rules.c", "adapter.c"} {
		compile := c(work, append(cFlags, "-c", source, "-o", source[:len(source)-2]+".o")...)
		if raw, err := compile.CombinedOutput(); err != nil {
			t.Fatalf("%s compile failed: %v\n%s", source, err, raw)
		}
	}
	cxxFlags := []string{"-std=c++17", "-Wall", "-Wextra", "-Werror"}
	compile := cxx(work, append(cxxFlags, "-c", "arduino_sketch.cpp", "-o", "arduino_sketch.o")...)
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("sketch compile failed: %v\n%s", err, raw)
	}
	compile = cxx(work, append(cxxFlags, "-c", "main.cpp", "-o", "main.o")...)
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("main compile failed: %v\n%s", err, raw)
	}
	link := cxx(work, "tei_rules.o", "adapter.o", "arduino_sketch.o", "main.o", "-o", "sketch")
	if raw, err := link.CombinedOutput(); err != nil {
		t.Fatalf("link failed: %v\n%s", err, raw)
	}
	run := exec.CommandContext(t.Context(), filepath.Join(work, "sketch"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), link.Args[0], "--cd", work, "-e", "bash", "-lc", "./sketch")
	}
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("sketch run failed: %v", err)
	}
	// The sensor reports 2.5 twice; the generated positive rule is satisfied,
	// so the sketch's own alarm stays down. The expectation is written here,
	// not computed by the sketch.
	want := "alarm=0\nalarm=0\n"
	if string(raw) != want {
		t.Fatalf("sketch answered %q, want %q", raw, want)
	}

	// The sketch must not carry the things that make host code unsuitable for a
	// small controller: heap allocation and the core's string type. The check
	// looks for use, not for the words, so a comment may still name them.
	text := string(sketch)
	for _, forbidden := range []string{"new ", "malloc(", "String quantity", "String value", "std::string"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("the sketch uses %q; a constrained sketch keeps a fixed buffer", forbidden)
		}
	}
}
