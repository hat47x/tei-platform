// This file keeps every area of docs/status.md named by exactly one row.
//
// Parallel sessions update the same row. When two branches edit it and the
// merge keeps both sides, the table ends up with two rows for one area, and
// they can state opposite things: one still lists a mechanism as 未接続 while
// the other describes it as implemented. Both render as normal rows, so the
// contradiction is invisible until someone reads the two side by side.
//
// Measured on 2026-12-14: 「規程ガバナンスの製品経路」 appeared twice. The older row
// listed 評価時点による期間の内外（`-as-of`、#8221）as 未接続; the newer row described
// deriving `exception_in_period` from `governance.exception.evaluated_on`. The
// replacement commit 13a08bab49 was a 1-insertion/1-deletion edit, so the second
// row came back through later merges (#8409, #8418, #8408) that kept both sides.
//
// The rule is exact: within the three-column table, the first cell (領域) is the
// area's name and must be unique. The header row and the separator row are not
// areas. A malformed row is left to TestStatusTableRowsHaveThreeColumns; this
// check only reads rows whose shape is already right, so the two checks report
// different defects instead of both firing on one broken line.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// duplicateStatusAreaProblems reports areas of docs/status.md named by more
// than one row.
func duplicateStatusAreaProblems(root string) ([]string, error) {
	path := filepath.Join(root, "docs", "status.md")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return duplicateStatusAreas(string(data)), nil
}

// duplicateStatusAreas is the comparison without file access, so the negative
// test can exercise it on a synthetic document.
//
// Only the first row of a contiguous table block can be the header, and only
// when a separator follows it. Deciding this per row instead would let a
// separator-shaped line in the middle of the table (`| : | : | : |`) promote
// the data row above it to "header" and hide a duplicate. Rows inside a fenced
// code block are examples, not areas.
func duplicateStatusAreas(text string) []string {
	lines := strings.Split(text, "\n")
	// firstLine remembers where an area was first named, so the message can
	// point at both rows instead of only the later one.
	firstLine := map[string]int{}
	var problems []string
	fenced := false
	for i := 0; i < len(lines); i++ {
		if isFenceDelimiter(lines[i]) {
			fenced = !fenced
			continue
		}
		if fenced || !strings.HasPrefix(lines[i], "|") {
			continue
		}
		// Collect the contiguous block of table lines starting here.
		start := i
		end := i
		for end+1 < len(lines) && strings.HasPrefix(lines[end+1], "|") {
			end++
		}
		firstDataRow := start
		if start+1 <= end && isStatusSeparatorRow(statusRowCells(lines[start+1])) {
			// lines[start] is the header, lines[start+1] the separator.
			firstDataRow = start + 2
		}
		for j := firstDataRow; j <= end; j++ {
			line := lines[j]
			if unescapedPipes(line) != statusTableColumns+1 {
				// Shape is another check's subject.
				continue
			}
			cells := statusRowCells(line)
			if len(cells) != statusTableColumns || isStatusSeparatorRow(cells) {
				continue
			}
			area := cells[0]
			if area == "" {
				continue
			}
			if first, seen := firstLine[area]; seen {
				problems = append(problems, fmt.Sprintf(
					"line %d repeats the area of line %d: %s", j+1, first, area))
				continue
			}
			firstLine[area] = j + 1
		}
		i = end
	}
	return problems
}

// isFenceDelimiter reports a Markdown code fence, whose table rows are examples.
func isFenceDelimiter(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

// statusRowCells splits a row on unescaped pipes and trims the outer empties.
func statusRowCells(line string) []string {
	var cells []string
	var cell strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '|' && !(i > 0 && line[i-1] == '\\') {
			cells = append(cells, cell.String())
			cell.Reset()
			continue
		}
		cell.WriteByte(line[i])
	}
	cells = append(cells, cell.String())
	// A row starts and ends with `|`, so the first and last pieces are empty.
	if len(cells) >= 2 {
		cells = cells[1 : len(cells)-1]
	}
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// isStatusSeparatorRow reports the `| --- | --- | --- |` rule under the header.
func isStatusSeparatorRow(cells []string) bool {
	for _, cell := range cells {
		if cell == "" {
			return false
		}
		for _, r := range cell {
			if r != '-' && r != ':' && r != ' ' {
				return false
			}
		}
	}
	return true
}

// TestStatusAreasAreNamedOnce pins the rule.
func TestStatusAreasAreNamedOnce(t *testing.T) {
	problems, err := duplicateStatusAreaProblems(repositoryRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("docs/status.md で同じ領域の行が複数あります:\n%s\n"+
			"マージで両側の行が残った可能性があります。新しい事実に合う行を1つ残し、"+
			"古い行を削除してください（残す行が古い行の参照を落とさないこと）。",
			strings.Join(problems, "\n"))
	}
}

// The check has to fail when an area is named twice, otherwise it cannot keep
// the rule true. This uses a synthetic document rather than editing status.md.
func TestStatusAreaCheckDetectsADuplicatedRow(t *testing.T) {
	body := "# status\n\n" +
		"| 領域 | 状況 | 確認先 |\n" +
		"| --- | --- | --- |\n" +
		"| alpha | first | [x](x.md) |\n" +
		"| beta | only once | [x](x.md) |\n" +
		"| alpha | rewritten by another branch | [x](x.md) |\n"

	problems := duplicateStatusAreas(body)
	if len(problems) != 1 {
		t.Fatalf("duplicateStatusAreas reported %d problems, want 1:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
	if !strings.Contains(problems[0], "alpha") ||
		!strings.Contains(problems[0], "line 7") ||
		!strings.Contains(problems[0], "line 5") {
		t.Fatalf("the message must name the area and both lines: %s", problems[0])
	}
}

// A header and a separator are not areas, and a malformed row belongs to the
// shape check. Neither may be reported here.
func TestStatusAreaCheckIgnoresHeaderSeparatorAndMalformedRows(t *testing.T) {
	body := "# status\n\n" +
		"| 領域 | 状況 | 確認先 |\n" +
		"| --- | --- | --- |\n" +
		"| gamma | a | [x](x.md) |\n" +
		"| broken | only two cells |\n" +
		"| broken | only two cells |\n"

	if problems := duplicateStatusAreas(body); len(problems) != 0 {
		t.Fatalf("expected no problems, got:\n%s", strings.Join(problems, "\n"))
	}
}

// A separator-shaped line in the middle of the table must not promote the data
// row above it to "header". Deciding the header per row hid the duplicate here.
func TestStatusAreaCheckIsNotFooledByASeparatorInsideTheTable(t *testing.T) {
	body := "# status\n\n" +
		"| 領域 | 状況 | 確認先 |\n" +
		"| --- | --- | --- |\n" +
		"| delta | first | [x](x.md) |\n" +
		"| : | : | : |\n" +
		"| delta | rewritten | [x](x.md) |\n"

	problems := duplicateStatusAreas(body)
	if len(problems) != 1 {
		t.Fatalf("a mid-table separator hid the duplicate; got %d problems:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
	if !strings.Contains(problems[0], "delta") {
		t.Fatalf("the message must name the area: %s", problems[0])
	}
}

// Rows inside a fenced code block are examples of the table, not areas.
func TestStatusAreaCheckIgnoresRowsInsideAFencedBlock(t *testing.T) {
	body := "# status\n\n" +
		"| 領域 | 状況 | 確認先 |\n" +
		"| --- | --- | --- |\n" +
		"| epsilon | real row | [x](x.md) |\n" +
		"\n" +
		"```markdown\n" +
		"| 領域 | 状況 | 確認先 |\n" +
		"| --- | --- | --- |\n" +
		"| epsilon | quoted example | [x](x.md) |\n" +
		"```\n"

	if problems := duplicateStatusAreas(body); len(problems) != 0 {
		t.Fatalf("a fenced example was counted as an area:\n%s",
			strings.Join(problems, "\n"))
	}
}
