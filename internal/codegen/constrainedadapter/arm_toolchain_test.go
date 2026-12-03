package constrainedadapter_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// armToolchain returns the directory holding the bare-metal ARM compiler, or
// false when this machine has none. A cross toolchain is not part of the Go
// build: it is optional equipment, so a test that needs it skips rather than
// fails.
//
// The search order is a path given by TEI_ARM_GCC_DIR, then arm-none-eabi-gcc
// on PATH, then the xPacks install directory. Nothing is downloaded and no
// package manager is invoked.
func armToolchain(t *testing.T) (dir string, found bool) {
	t.Helper()
	var candidates []string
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
