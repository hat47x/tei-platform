package cemit_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
)

// armToolchain returns the directory holding the bare-metal ARM compiler, or
// false when this machine has none. A cross toolchain is not part of the Go
// build: it is optional equipment, so the test skips rather than fails.
//
// The search order is: a path given by TEI_ARM_GCC_DIR, then arm-none-eabi-gcc
// on PATH, then the xPacks install directory this repository's development
// machine uses. Nothing is downloaded and no package manager is invoked.
func armToolchain(t *testing.T) (dir string, found bool) {
	t.Helper()
	candidates := []string{}
	if fromEnv := os.Getenv("TEI_ARM_GCC_DIR"); fromEnv != "" {
		candidates = append(candidates, fromEnv)
	}
	if path, err := exec.LookPath("arm-none-eabi-gcc"); err == nil {
		candidates = append(candidates, filepath.Dir(path))
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		matches, _ := filepath.Glob(filepath.Join(appData, "xPacks", "@xpack-dev-tools",
			"arm-none-eabi-gcc", "*", ".content", "bin"))
		candidates = append(candidates, matches...)
	}
	for _, candidate := range candidates {
		name := "arm-none-eabi-gcc"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if _, err := os.Stat(filepath.Join(candidate, name)); err == nil {
			return candidate, true
		}
	}
	t.Skip("no bare-metal ARM compiler: set TEI_ARM_GCC_DIR or install arm-none-eabi-gcc")
	return "", false
}

// TestCemitFitsAFreestandingTarget cross-compiles the generated rules for a
// Cortex-M0+, the smallest core the generated code claims to suit, and checks
// what the decision path needs beyond the C standard library itself.
//
// The checks are about linkage, not size: a freestanding link supplies no
// malloc, no stdio and no compiler runtime unless the program writes one. So
// the object must not reference memset (which struct-wide initialisation
// produces) or the 64-bit multiply helper (which a 64-bit product produces).
// A size report is logged for the record, but it is not asserted: the exact
// number of bytes depends on the compiler version.
func TestCemitFitsAFreestandingTarget(t *testing.T) {
	bin, ok := armToolchain(t)
	if !ok {
		return
	}
	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixture(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range out.Files {
		if err := os.WriteFile(filepath.Join(dir, file.Path), file.Content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exe := func(name string) string {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		return filepath.Join(bin, name)
	}
	compile := exec.CommandContext(t.Context(), exe("arm-none-eabi-gcc"),
		"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic",
		"-Os", "-mcpu=cortex-m0plus", "-mthumb", "-ffunction-sections", "-fdata-sections",
		"-c", "tei_rules.c", "-o", "tei_rules.o")
	compile.Dir = dir
	if raw, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Cortex-M0+ compile failed: %v\n%s", err, raw)
	}
	version, err := exec.CommandContext(t.Context(), exe("arm-none-eabi-gcc"), "--version").Output()
	if err != nil {
		t.Fatalf("compiler version: %v", err)
	}
	t.Logf("compiler:\n%s", version)

	undefined, err := runIn(t, dir, exe("arm-none-eabi-nm"), "-u", "tei_rules.o")
	if err != nil {
		t.Fatalf("nm: %v\n%s", err, undefined)
	}
	t.Logf("undefined symbols:\n%s", undefined)
	for _, forbidden := range []string{"memset", "memcpy", "malloc", "printf", "__aeabi_lmul", "__aeabi_ldivmod", "__aeabi_uldivmod"} {
		if strings.Contains(string(undefined), " "+forbidden+"\n") {
			t.Errorf("the object needs %s, which a freestanding target cannot be assumed to supply", forbidden)
		}
	}

	size, err := runIn(t, dir, exe("arm-none-eabi-size"), "-A", "tei_rules.o")
	if err != nil {
		t.Fatalf("size: %v\n%s", err, size)
	}
	t.Logf("size report:\n%s", size)
	var text, rodata int
	for _, line := range strings.Split(string(size), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		var value int
		if _, err := fmt.Sscanf(fields[1], "%d", &value); err != nil {
			continue
		}
		// -ffunction-sections names each function's section .text.<symbol>,
		// and a local constant gets .rodata.<name>, so the prefix is what is
		// matched, not the bare name.
		switch {
		case strings.HasPrefix(fields[0], ".text"):
			text += value
		case strings.HasPrefix(fields[0], ".rodata"):
			rodata += value
		}
	}
	t.Logf("Cortex-M0+ .text=%d bytes .rodata=%d bytes", text, rodata)
	if text <= 0 {
		t.Fatal("the size report names no .text, so the object was not built")
	}
	// A check that fits in a small MCU must not pull a runtime in. The bound
	// is loose: it catches an accidental standard-library dependency or a
	// second copy of the comparison, not a few instructions of growth.
	if total := text + rodata; total > 4096 {
		t.Errorf("the rules need %d bytes of code and read-only data, more than a small MCU should spend on one check", total)
	}
}

// runIn runs one toolchain command in dir and returns its combined output. The
// compiler is invoked directly, not through a shell, so a relative object name
// resolves against dir and not against the test process.
func runIn(t *testing.T, dir, name string, args ...string) ([]byte, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}
