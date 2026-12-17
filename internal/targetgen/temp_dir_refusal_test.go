package targetgen

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// A first-time caller met `make the build directory: mkdir …\Temp\tei-observe-target-…:
// Access is denied.` and looked at -out and the Workspace, while the directory to
// fix was TEMP (#9080, found by the fresh-AI walkthrough runs). The refusal must
// name TEMP.
func TestTheObservationRefusalNamesTemp(t *testing.T) {
	cause := errors.New("Access is denied.")
	err := tempDirRefusal("observe the target", cause)
	if err == nil {
		t.Fatal("the refusal swallowed its cause")
	}
	message := err.Error()
	if !strings.Contains(message, "TEMP") {
		t.Fatalf("the refusal does not name TEMP: %s", message)
	}
	if dir := os.TempDir(); dir != "" && !strings.Contains(message, dir) {
		t.Fatalf("the refusal does not name the temp directory (%s): %s", dir, message)
	}
	if !strings.Contains(message, "observe the target") {
		t.Fatalf("the refusal does not say which step needed the directory: %s", message)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("the refusal does not keep the cause wrapped: %v", err)
	}
}
