package main

import (
	"fmt"
	"os"
	"testing"

	"tei/tools/reference-application-binary/internal/appgen"
)

// TestMain gives the builds of this test run one pair of Go caches. Each test
// used to download and compile the same dependencies from empty caches. The
// directory is new for each run, so nothing carries over between runs.
func TestMain(m *testing.M) {
	os.Exit(func() int {
		dir, err := os.MkdirTemp("", "tei-application-binary-caches-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(dir)
		defer appgen.ShareBuildCaches(dir)()
		return m.Run()
	}())
}
