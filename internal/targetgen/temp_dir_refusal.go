package targetgen

import (
	"fmt"
	"os"
)

// tempDirRefusal names the directory the generator could not create under TEMP.
//
// `make the build directory: mkdir C:\Users\…\Temp\tei-observe-target-…: Access
// is denied.` left a first-time caller looking at -out and at the Workspace,
// while the path to fix was TEMP itself (#9080 / the fresh-AI walkthrough runs).
// The build has two scratch directories: the build directory under the parent of
// -out, and this observation directory under TEMP.
func tempDirRefusal(step string, cause error) error {
	dir := os.TempDir()
	if dir == "" {
		return fmt.Errorf("%s needs a writable TEMP directory: %w", step, cause)
	}
	return fmt.Errorf("%s needs a writable TEMP directory (%s): %w", step, dir, cause)
}
