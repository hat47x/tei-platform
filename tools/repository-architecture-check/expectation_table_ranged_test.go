package architecturecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The design record states that a change to an expectation table's rows is
// automatically followed by the tests: the Go-side readers range over
// `Cases()`, so a row that is added or removed is judged without anyone editing
// the test. This test fixes that claim mechanically.
//
// Why: if a future reader stopped ranging over `Cases()` and picked rows by
// hand, a new case would pass unjudged while the table still promised that both
// paths meet every entry. The table's own comment says a disagreement shows up
// as "a table entry one of them cannot meet"; that only works while every entry
// is actually asked.
//
// The scan reuses the pairing established by
// TestEveryExpectationTableIsReadByBothPaths: for each expectation package, its
// Go-side reader must call `<pkg>.Cases()` and range over the result. An import
// that only references the package (or a partial read by hand) fails here.

// TestEveryGoSideReaderRangesOverTheWholeTable fixes that the Go-side reader of
// each expectation table judges every case, by ranging over `Cases()`.
func TestEveryGoSideReaderRangesOverTheWholeTable(t *testing.T) {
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
		goSide := importedUnder(t, "tei/internal/codegen/"+table,
			filepath.FromSlash(goSideRoot), strings.Fields(goSideMarkers))
		if len(goSide) == 0 {
			t.Errorf("the expectation table %s has no Go-side reader; TestEveryExpectationTableIsReadByBothPaths should have failed first", table)
			continue
		}
		ranges := false
		for _, file := range goSide {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			body := string(raw)
			if strings.Contains(body, table+".Cases()") {
				ranges = true
			}
			// A reader that slices the table picks rows by hand, so a row added
			// to the table would pass unjudged. Slicing is a symptom of exactly
			// the failure this test exists for.
			if strings.Contains(body, table+".Cases()[:") {
				t.Errorf("the Go-side reader %s slices %s.Cases() (hand-picked rows); a row added to the table would pass unjudged", file, table)
			}
		}
		if !ranges {
			t.Errorf("no Go-side reader of %s ranges over %s.Cases(); rows added to the table would pass unjudged", table, table)
		}
	}
}
