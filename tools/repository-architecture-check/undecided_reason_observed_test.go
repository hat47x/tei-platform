package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each undecided reason that the evaluator defines must be **observed** by at
// least one test: a real-database test (under `cmd/tei`), a scenario test that
// drives `executeScenarioValidations` (also under `cmd/tei`), or a Go-side
// shared-table test (under `internal/semantic/validationeval`).
//
// Measured need (2026-12-10): a new reason added to the evaluator's
// `UndecidedReason` constants could leave the repository without any test that
// observes it — the reason is defined, but no test drives a rule into that
// state and asserts the reason string. The reason would be defined but
// unobservable, and nothing would fail.
//
// This test scans the evaluator's reason constants, then requires each reason's
// wire string to appear in at least one non-test file of the evaluator, **and**
// in at least one test file (the observer). It reads text: it cannot tell
// whether the observer drives the evaluator into the reason's condition, only
// that the reason string is asserted somewhere.
//
// A reason whose wire string appears only in the evaluator's own source
// (constants and logic) and nowhere in any test is unobserved and fails here.

const (
	reasonSourcePath    = "../../internal/semantic/validationeval/reading.go"
	observerTestDirs    = "../../cmd/tei"
	observerInternalDir = "../../internal/semantic"
)

// TestEveryUndecidedReasonIsObservedByATest fixes that each undecided reason
// is asserted by at least one test outside the evaluator's own source.
func TestEveryUndecidedReasonIsObservedByATest(t *testing.T) {
	raw, err := os.ReadFile(filepath.FromSlash(reasonSourcePath))
	if err != nil {
		t.Fatal(err)
	}
	reasons := undecidedReasonStrings(string(raw))
	if len(reasons) == 0 {
		t.Fatal("no undecided reasons found in the evaluator")
	}

	// Collect every test file that could observe a reason: cmd/tei and the
	// evaluator's own package (shared-table tests live there).
	observerFiles := collectTestFiles(t, filepath.FromSlash(observerTestDirs))
	observerFiles = append(observerFiles, collectTestFiles(t, filepath.FromSlash(observerInternalDir))...)

	// A test may reference the constant instead of the literal string, so both
	// spellings count as an observation.
	for reason := range reasons {
		observed := false
		for _, file := range observerFiles {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			body := string(raw)
			if strings.Contains(body, `"`+reason+`"`) {
				observed = true
				break
			}
			if strings.Contains(body, reasonCamelName(reason)) {
				observed = true
				break
			}
		}
		if !observed {
			t.Errorf("the undecided reason %q is defined in the evaluator but asserted by no test under %s or %s; add a test that drives a rule into this reason and asserts its wire string", reason, observerTestDirs, observerInternalDir)
		}
	}
}

// reasonCamelName converts a wire string (e.g. "read-attempt-unknown") to the
// Go constant's field name (e.g. "ReadAttemptUnknown") that a test may
// reference instead of the wire string.
func reasonCamelName(wire string) string {
	parts := strings.Split(wire, "-")
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]))
		b.WriteString(part[1:])
	}
	return "Undecided" + b.String()
}

// collectTestFiles returns the _test.go files under root, recursively.
func collectTestFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == ".scratch" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// undecidedReasonStrings extracts the wire strings of every undecided reason
// constant in the given source.
func undecidedReasonStrings(source string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(source, "\n") {
		if !strings.Contains(line, "UndecidedReason = ") {
			continue
		}
		if open := strings.Index(line, `"`); open >= 0 {
			if close := strings.Index(line[open+1:], `"`); close >= 0 {
				out[line[open+1:open+1+close]] = true
			}
		}
	}
	return out
}
