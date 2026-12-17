package main

import (
	"fmt"
)

// buildDirFailure names the directory -build writes its scratch under, and the
// fact that it is the parent of -out. "make the build directory: mkdir …: Access
// is denied." alone left a first-time caller guessing which path to fix: the
// scratch directory is not under TMP/TEMP, it is under the parent of -out
// (#9080, found by the fresh-AI walkthrough measurement).
func buildDirFailure(parent string, cause error) error {
	return fmt.Errorf("make the build directory under the parent of -out (%s): %w", parent, cause)
}
