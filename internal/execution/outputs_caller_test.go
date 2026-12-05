package execution_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// The output projection (`ProjectOutputs`/`RenderOutputs`/`RowReader`) used to
// have tests but no production caller: `execution.RunPlan` is still called from
// no production code, so nothing composed a run and then read its declared
// outputs. That gap is now closed for the count path - `tei run-plan
// -output-dsn` calls `ProjectOutputs` through `MappedRowReader` - so this guard
// changed from "there must be no caller" to "the one caller must stay".
//
// What it still protects: the projection must not quietly lose its only
// production caller and go back to being tested-but-unreachable, and a *second*
// production caller must be a deliberate act (reported, then added below),
// because two callers would mean two answers about what an output count is.
func TestOutputProjectionHasItsOneProductionCaller(t *testing.T) {
	root := moduleRootOf(t)
	callers := productionUseOf(t, root, "ProjectOutputs", "RenderOutputs", "RowReader")

	want := "cmd/tei/cli_run_plan.go"
	var others []string
	for _, caller := range callers {
		if skipOutputProjectionDefinition(caller) {
			continue
		}
		if caller == want {
			continue
		}
		others = append(others, caller)
	}
	found := false
	for _, caller := range callers {
		if caller == want {
			found = true
		}
	}
	if !found {
		t.Errorf("%s no longer uses the output projection; it went back to being tested but unreachable. "+
			"Either restore the caller or restore the old guard and docs/status.md claim", want)
	}
	for _, caller := range others {
		t.Errorf("%s also uses the output projection; a second caller must be a deliberate decision, "+
			"because two callers would mean two answers about what an output count is", caller)
	}
	if len(callers) == 0 {
		t.Fatal("no reference to the output projection was found; the check would pass for the wrong reason")
	}
}

// skipOutputProjectionDefinition reports whether the file is the projection's
// own implementation. `outputs_reader.go` is one of those files even though its
// name does not start with `outputs.go`: it implements RowReader.
func skipOutputProjectionDefinition(relativePath string) bool {
	switch {
	case strings.HasPrefix(relativePath, "internal/execution/outputs"):
		return true
	case strings.HasPrefix(relativePath, "internal/execution/outputs_reader"):
		return true
	default:
		return false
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
