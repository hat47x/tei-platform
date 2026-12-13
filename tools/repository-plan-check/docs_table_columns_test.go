// This file keeps the tables in the user-facing documents (docs/) from breaking.
//
// A Markdown table's column count is fixed by its header row, so a row with an
// extra unescaped `|` has its tail dropped by the renderer, and a `|` inside a
// cell must be written `\|`. Two merges in one evening left eleven such rows in
// docs/ (`docs/agent-knowledge.md` nine, `docs/plugins.md` one); the damage is
// invisible in a diff and only shows on the rendered page.
//
// Measured 2026-12-14: after repairing those rows, docs/ has zero rows whose
// cell count disagrees with their header.
//
// plan/ is deliberately exempt: its design documents are records, and rewriting
// a record's table changes the record. The measurement covering plan/ was 36
// rows, all in design documents.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// tableSeparatorRe matches a Markdown table's separator row (`| --- | --- |`).
var tableSeparatorRe = regexp.MustCompile(`^\|[\s:|-]+\|$`)

// tableCellCount counts the cells of one table row, treating `\|` as data.
func tableCellCount(line string) int {
	// replace escaped pipes with a placeholder so they do not split
	protected := strings.ReplaceAll(line, `\|`, "\x00")
	trimmed := strings.TrimSpace(protected)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	if trimmed == "" {
		return 0
	}
	return len(strings.Split(trimmed, "|"))
}

// docsTableProblems reports docs/ table rows whose cell count differs from the
// header of the table they belong to.
func docsTableProblems(root string) ([]string, error) {
	docsDir := filepath.Join(root, "docs")
	var problems []string
	err := filepath.WalkDir(docsDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // a vanished path is another check's concern
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		rel, _ := filepath.Rel(root, path)
		problems = append(problems, tableRowsOf(filepath.ToSlash(rel), string(data))...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(problems)
	return problems, nil
}

// tableRowsOf is the comparison without file access, so the negative test can
// exercise it on a synthetic document.
func tableRowsOf(rel, text string) []string {
	var problems []string
	inFence := false
	header := -1
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			header = -1
			continue
		}
		if inFence || !strings.HasPrefix(line, "|") {
			header = -1
			continue
		}
		cells := tableCellCount(line)
		if header < 0 {
			header = cells
			continue
		}
		if tableSeparatorRe.MatchString(strings.TrimSpace(line)) {
			continue
		}
		if cells != header {
			problems = append(problems, fmt.Sprintf(
				"%s:%d has %d cells but its table header has %d", rel, i+1, cells, header))
		}
	}
	return problems
}

// TestUserFacingTablesKeepTheirColumnCount pins the rule.
func TestUserFacingTablesKeepTheirColumnCount(t *testing.T) {
	problems, err := docsTableProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("docs/ の表で、行のセル数がヘッダと食い違っています:\n%s\n"+
			"セル内の `|` は `\\|` と書いてください（書かないと行の末尾が落ちます）。",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail when a row breaks the table, otherwise it cannot keep
// the rule true. This uses a synthetic document rather than editing docs/.
func TestUserFacingTableCheckDetectsABrokenRow(t *testing.T) {
	body := "# doc\n\n" +
		"| 項目 | 内容 |\n" +
		"| --- | --- |\n" +
		"| good | a |\n" +
		"| stray | `x|y` splits |\n" +
		"| escaped | `x\\|y` is fine |\n" +
		"| no-closing-pipe | tail | extra\n"

	problems := tableRowsOf("docs/x.md", body)
	if len(problems) != 2 {
		t.Fatalf("tableRowsOf reported %d problems, want 2:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
}

// A table inside a fenced code block is a sample, not the document's table.
func TestUserFacingTableCheckIgnoresFencedTables(t *testing.T) {
	body := "# doc\n\n" +
		"```\n" +
		"| a | b |\n" +
		"| --- | --- |\n" +
		"| one | two | three |\n" +
		"```\n"

	if problems := tableRowsOf("docs/x.md", body); len(problems) != 0 {
		t.Fatalf("tableRowsOf=%v, want none", problems)
	}
}
