package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The acceptance truth tables for the shipped operators live in
// `internal/codegen/<operator>expectations` packages. Their stated purpose is
// that **both** realization paths read the same hand-written table, so a
// disagreement between the paths shows up as a table entry one of them cannot
// meet. That purpose only holds while every table is actually imported by both
// sides.
//
// Measured need: nothing checked the pairing. A new operator's table could be
// imported only by the codegen side, leaving the Go evaluator judged by other
// means while the shared-table guarantee silently did not apply to it.
//
// This test scans the expectation packages and requires each of them to be
// imported at least once by a Go-evaluator-side test (under
// `internal/semantic/`) and at least once by an embedded-path test (under
// `internal/codegen/cemit` or `internal/codegen/constrainedadapter`).
//
// It reads imports as text: it cannot tell whether a test judges every case,
// only that the table is wired into both paths. The shared tests that range
// over `Cases()` judge every case; that property is their own.

const (
	expectationsDir = "../../internal/codegen"
	goSideRoot      = "../../internal/semantic"
	embeddedRoot    = "../../internal/codegen"
	expectSuffix    = "expectations"
	goSideMarkers   = "/validationeval/ /validationgen/"
	embeddedMarkers = "/cemit/ /constrainedadapter/"
)

// TestEveryExpectationTableIsReadByBothPaths fixes that every expectation
// package is imported by both the Go evaluator side and the embedded side.
func TestEveryExpectationTableIsReadByBothPaths(t *testing.T) {
	entries, err := os.ReadDir(filepath.FromSlash(expectationsDir))
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !strings.HasSuffix(name, expectSuffix) {
			continue
		}
		tableFile := filepath.Join(expectationsDir, name, "table.go")
		if _, err := os.Stat(filepath.FromSlash(tableFile)); err != nil {
			continue
		}
		tables = append(tables, name)
	}
	if len(tables) == 0 {
		t.Fatal("no expectation packages found under internal/codegen")
	}

	for _, table := range tables {
		importPath := "tei/internal/codegen/" + table
		goSide := importedUnder(t, importPath, filepath.FromSlash(goSideRoot), strings.Fields(goSideMarkers))
		embedded := importedUnder(t, importPath, filepath.FromSlash(embeddedRoot), strings.Fields(embeddedMarkers))
		if len(goSide) == 0 {
			t.Errorf("the expectation table %s is imported by no Go-evaluator-side test under internal/semantic; the table's guarantee that both paths read it does not apply to this operator", importPath)
		}
		if len(embedded) == 0 {
			t.Errorf("the expectation table %s is imported by no embedded-path test under internal/codegen/cemit or constrainedadapter; the table's guarantee that both paths read it does not apply to this operator", importPath)
		}
	}
}

// importedUnder returns the files under root that import importPath and whose
// path contains one of the path markers. The markers keep a stray mention in an
// unrelated package from counting.
func importedUnder(t *testing.T, importPath, root string, markers []string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		matched := false
		for _, marker := range markers {
			if strings.Contains(filepath.ToSlash(path), marker) {
				matched = true
				break
			}
		}
		if !matched {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), `"`+importPath+`"`) {
			out = append(out, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
