package main

import (
	"log"
	"os"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// TestMain gives every test in this package one shared Go build cache for the
// whole test process. Without it, every generated application in these tests
// downloads modernc.org/sqlite and compiles it again (about 75 s per build).
// The shared cache lives in a directory created here and removed when the
// tests finish. Outside tests (the environment variable is unset) each build
// keeps its cache inside its own generated source directory, where the
// caller's cleanup of that directory removes it.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "tei-appgen-test-cache-")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.Setenv(appgen.SharedBuildCacheEnv, root); err != nil {
		log.Fatal(err)
	}
	code := m.Run()
	os.Unsetenv(appgen.SharedBuildCacheEnv)
	if err := os.RemoveAll(root); err != nil {
		log.Printf("remove shared test build cache: %v", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}
