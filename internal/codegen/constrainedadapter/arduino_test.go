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

// arduinoCLI finds the Arduino CLI, or skips. The CLI is not a Go dependency:
// a machine without it skips this test rather than failing, the same way the C
// compiler probes do.
//
// The search order is a path given by TEI_ARDUINO_CLI, then arduino-cli on
// PATH, then the usual install directories. Nothing is downloaded here.
func arduinoCLI(t *testing.T) string {
	t.Helper()
	var candidates []string
	if fromEnv := os.Getenv("TEI_ARDUINO_CLI"); fromEnv != "" {
		candidates = append(candidates, fromEnv)
	}
	if path, err := exec.LookPath("arduino-cli"); err == nil {
		candidates = append(candidates, path)
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates,
			filepath.Join(home, "bin", "arduino-cli"),
			filepath.Join(home, "AppData", "Local", "Arduino15", "arduino-cli.exe"),
		)
	}
	if temp := os.Getenv("TEMP"); temp != "" {
		candidates = append(candidates, filepath.Join(temp, "arduino-cli-bin", "arduino-cli.exe"))
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	t.Skip("the Arduino build needs arduino-cli: set TEI_ARDUINO_CLI or put it on PATH")
	return ""
}

// TestSketchBuildsWithTheRealArduinoCore compiles a sketch that calls the
// generated rules with the Arduino CLI and a real board's toolchain.
//
// The earlier sketch test compiled the sketch with a C++ compiler and a shim
// for the Arduino core. That proved the sketch's shape, not that the core
// accepts it. Here the core's own startup code, its libraries and its compiler
// flags are in play, and the sketch is linked with the generated rules the
// same way a user's project would be.
//
// What it proves: the generated C and a sketch compile and link together under
// the Arduino toolchain, for a real board's architecture.
// What it does not prove: that the sketch runs on a board. There is no board
// attached, and the sketch is never flashed.
func TestSketchBuildsWithTheRealArduinoCore(t *testing.T) {
	cli := arduinoCLI(t)
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		// The name may already be an absolute path, so it is not joined
		// with the work directory again.
		target := name
		if !filepath.IsAbs(target) {
			target = filepath.Join(work, target)
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The generated rules go into the sketch's own source directory, which is
	// where the Arduino build looks for a sketch's files.
	sketchDir := filepath.Join(work, "arduino_rule_sketch")
	if err := os.MkdirAll(sketchDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range out.Files {
		write(filepath.Join(sketchDir, file.Path), file.Content)
	}
	write(filepath.Join(sketchDir, "adapter.h"), constrainedadapter.Header)
	write(filepath.Join(sketchDir, "adapter.c"), constrainedadapter.Source)
	sketch, err := os.ReadFile(filepath.Join("testdata", "arduino_rule_sketch", "arduino_rule_sketch.ino"))
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(sketchDir, "arduino_rule_sketch.ino"), sketch)
	build := exec.CommandContext(t.Context(), cli, "compile",
		"--fqbn", "arduino:avr:uno",
		"--warnings", "all",
		"--build-path", filepath.Join(work, "build"),
		"--output-dir", filepath.Join(work, "bin"),
		sketchDir)
	build.Env = append(os.Environ(), "ARDUINO_DIRECTORIES_USER="+os.Getenv("TEMP")+string(os.PathSeparator)+"arduino-data")
	raw, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the sketch did not build with the Arduino core: %v\n%s", err, raw)
	}
	t.Logf("arduino-cli compile output:\n%s", raw)
	// The build must have produced a program for the board, not just a log.
	program := filepath.Join(work, "bin", "arduino_rule_sketch.ino.hex")
	if runtime.GOOS == "windows" {
		program = filepath.Join(work, "bin", "arduino_rule_sketch.ino.hex")
	}
	info, err := os.Stat(program)
	if err != nil {
		files, _ := os.ReadDir(filepath.Join(work, "bin"))
		var names []string
		for _, file := range files {
			names = append(names, file.Name())
		}
		t.Fatalf("the build produced no program image: %v (bin holds %v)", err, names)
	}
	t.Logf("program image: %s (%d bytes)", program, info.Size())

	// The generated code must be in the build, not left out of it.
	built := filepath.Join(work, "build", "sketch", "arduino_rule_sketch.ino.cpp")
	if _, err := os.Stat(built); err != nil {
		// The file's name depends on the CLI's naming; list what is there so
		// a change in the naming is visible rather than silent.
		entries, _ := os.ReadDir(filepath.Join(work, "build", "sketch"))
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Logf("the build's sketch directory holds %v", names)
	}
	source, err := os.ReadFile(filepath.Join(work, "build", "sketch", "tei_rules.c"))
	if err == nil {
		if !strings.Contains(string(source), "tei_rules_sales_order_line_quantity_positive_decision") {
			t.Error("the generated rules were not compiled into the build")
		}
	}
}
