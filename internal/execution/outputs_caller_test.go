package execution_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The output projection (`ProjectOutputs`/`RenderOutputs`/`RowReader`) in
// outputs.go has tests but no production caller: `execution.RunPlan` itself is
// called from no production code yet, so nothing composes a run and then reads
// its declared outputs. That is a real, recorded gap (docs/status.md says the
// report formatting is 未着手), and it is fine while it is *known*.
//
// What is not fine is the gap becoming invisible. The code has tests, so a
// reader of the test output would take the feature for connected, and nothing
// would fail if a second, divergent output renderer appeared next to it. This
// test makes the arrangement a checked fact: it fails when a production caller
// appears (then the 未着手 claim must change) and when the identifiers vanish
// (then this test must go with them).
func TestOutputProjectionHasNoProductionCallerYet(t *testing.T) {
	root := moduleRootOf(t)
	callers := productionUseOf(t, root, "ProjectOutputs", "RenderOutputs", "RowReader")
	for _, caller := range callers {
		if strings.HasPrefix(caller, "internal/execution/outputs") {
			continue // the definitions themselves
		}
		t.Errorf("%s now uses the output projection; remove this guard and update docs/status.md, "+
			"because the 未着手 claim is no longer true", caller)
	}
}

// productionUseOf returns `relative/path.go` for every non-test file under
// internal/, cmd/ and tools/ that mentions one of the identifiers.
func productionUseOf(t *testing.T, root string, identifiers ...string) []string {
	t.Helper()
	pattern := regexp.MustCompile(`\b(` + strings.Join(identifiers, "|") + `)\b`)
	var out []string
	for _, dir := range []string{"internal", "cmd", "tools"} {
		base := filepath.Join(root, dir)
		err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			source, readErr := os.ReadFile(path)
			if readErr != nil {
				if os.IsNotExist(readErr) {
					return nil
				}
				return readErr
			}
			if !pattern.Match(source) {
				return nil
			}
			relative, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			out = append(out, filepath.ToSlash(relative))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(out) == 0 {
		t.Fatal("no reference to the output projection was found; the check would pass for the wrong reason")
	}
	return out
}

// moduleRootOf finds the repository root from this test file.
func moduleRootOf(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test source file")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
