// This file keeps docs/status.md a well-formed three-column table.
//
// status.md states, for each implemented area, what the area does (状態) and
// which evidence stands behind it (根拠). Parallel sessions rewrite rows in
// place, and the edit can leave a row with two cells or with a stray pipe that
// splits a cell in three. Both are invisible on screen once GitHub renders the
// row next to 75 neighbours.
//
// Measured on 2026-12-13: four rows were malformed. Three had lost their 根拠
// cell (one of them was written without one and carried the design link inside
// the 状態 cell), and one had an unescaped `|` inside inline code
// (`go|c`), splitting a cell.
//
// The rule is exact: a row of the three-column table has exactly four
// unescaped `|` characters (the outer two plus two separators). A cell that
// needs a literal pipe escapes it as `\|`, so an unescaped one is always a
// mistake.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const statusTableColumns = 3

// statusRowShapeProblems reports rows of docs/status.md whose unescaped pipe
// count does not describe statusTableColumns cells.
func statusRowShapeProblems(root string) ([]string, error) {
	path := filepath.Join(root, "docs", "status.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return malformedStatusRows(string(data)), nil
}

// malformedStatusRows is the comparison without file access, so the negative
// test can exercise it on a synthetic document.
func malformedStatusRows(text string) []string {
	var problems []string
	for i, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		pipes := unescapedPipes(line)
		if pipes == statusTableColumns+1 {
			continue
		}
		problems = append(problems, fmt.Sprintf(
			"line %d: %d unescaped `|` (a %d-column row needs %d): %s",
			i+1, pipes, statusTableColumns, statusTableColumns+1, truncateForMessage(line)))
	}
	return problems
}

// unescapedPipes counts `|` characters that are not preceded by a backslash.
func unescapedPipes(line string) int {
	n := 0
	for i := 0; i < len(line); i++ {
		if line[i] != '|' {
			continue
		}
		if i > 0 && line[i-1] == '\\' {
			continue
		}
		n++
	}
	return n
}

func truncateForMessage(line string) string {
	const limit = 90
	if len(line) <= limit {
		return line
	}
	return line[:limit] + "…"
}

// TestStatusTableRowsHaveThreeColumns pins the rule.
func TestStatusTableRowsHaveThreeColumns(t *testing.T) {
	problems, err := statusRowShapeProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("docs/status.md の表の行が3列になっていません:\n%s\n"+
			"根拠の列を補うか、セル内の `|` を `\\|` にしてください。",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail when a row is malformed, otherwise it cannot keep the
// rule true. This uses a synthetic document rather than editing status.md.
func TestStatusTableShapeCheckDetectsAMalformedRow(t *testing.T) {
	body := "# status\n\n" +
		"| 項目 | 内容 | 根拠 |\n" +
		"| --- | --- | --- |\n" +
		"| good | a | [x](x.md) |\n" +
		"| missing-evidence | only two cells |\n" +
		"| stray-pipe | `go|c` splits the cell | [x](x.md) |\n" +
		"| escaped-pipe | `go\\|c` is fine | [x](x.md) |\n"

	problems := malformedStatusRows(body)
	if len(problems) != 2 {
		t.Fatalf("malformedStatusRows reported %d problems, want 2:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
	for _, p := range problems {
		if !strings.Contains(p, "missing-evidence") && !strings.Contains(p, "stray-pipe") {
			t.Fatalf("unexpected problem reported: %s", p)
		}
	}
}
