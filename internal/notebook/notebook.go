package notebook

// A notebook is a Markdown document with fenced `tei` cells. Everything that
// is not a `tei` fence is prose and is never executed. The parser is one
// pass over lines: it does not re-read the file, and it refuses an
// unterminated fence rather than treating the rest of the document as code.
//
// A fence of any language is a block: the parser enters it for every opening
// fence and only executes the block whose info string is `tei` or
// `tei-notebook`. A tei example inside a plain `markdown` fence therefore
// stays an example; the inner backticks are text, not a nested cell.
//
// Indentation follows Markdown: up to three leading spaces still open a fence,
// while four or more make an indented code block. An indented example must not
// become executable just because its line was trimmed before the check.

import (
	"fmt"
	"strings"
)

// CellKind distinguishes prose from an executed cell.
type CellKind string

const (
	// CellMarkdown is prose. It is rendered, never evaluated.
	CellMarkdown CellKind = "markdown"
	// CellCode is a fenced `tei` cell. Its text is executed by one Session.
	CellCode CellKind = "code"
)

// Cell is one block of a notebook. StartLine is 1-based and names the fence
// line for a code cell, or the first prose line otherwise.
type Cell struct {
	Kind      CellKind
	Text      string
	Info      string
	StartLine int
}

// Notebook is a parsed document. Title is the first level-1 heading before any
// code cell, or empty when the document has none.
type Notebook struct {
	Title string
	Cells []Cell
}

// ParseNotebook splits a Markdown document into prose and code cells. The
// accepted fence info strings are `tei` and `tei-notebook`; any other fence is
// kept as prose, so a notebook can show an example of another language without
// running it.
func ParseNotebook(source string) (*Notebook, error) {
	source = strings.TrimPrefix(source, "\uFEFF")
	source = strings.ReplaceAll(source, "\r\n", "\n")
	source = strings.ReplaceAll(source, "\r", "\n")
	lines := strings.Split(source, "\n")
	notebook := &Notebook{}
	var prose strings.Builder
	proseStart := 1

	flushProse := func() {
		text := strings.Trim(prose.String(), "\n")
		if text != "" {
			notebook.Cells = append(notebook.Cells, Cell{Kind: CellMarkdown, Text: text, StartLine: proseStart})
		}
		prose.Reset()
	}

	titleSet := false
	codeFence := false
	fenceChar := byte(0)
	fenceLength := 0
	fenceInfo := ""
	fenceStart := 0
	var fenceBody strings.Builder
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		lineNumber := index + 1
		if fenceChar != 0 {
			if isFenceClose(strings.TrimSpace(line), fenceChar, fenceLength) {
				if codeFence {
					notebook.Cells = append(notebook.Cells, Cell{
						Kind:      CellCode,
						Text:      strings.TrimRight(fenceBody.String(), "\n"),
						Info:      fenceInfo,
						StartLine: fenceStart,
					})
				} else {
					// The whole non-tei block stays prose, including its
					// opening and closing markers, so an example remains an
					// example in the report.
					if prose.Len() == 0 {
						proseStart = fenceStart
					}
					prose.WriteString(strings.Repeat(string(fenceChar), fenceLength))
					if fenceInfo != "" {
						prose.WriteString(fenceInfo)
					}
					prose.WriteByte('\n')
					prose.WriteString(fenceBody.String())
					prose.WriteString(line)
					prose.WriteByte('\n')
				}
				fenceBody.Reset()
				fenceChar, fenceLength, fenceInfo, codeFence = 0, 0, "", false
				continue
			}
			fenceBody.WriteString(line)
			fenceBody.WriteByte('\n')
			continue
		}
		if info, marker, length, ok := openFence(line); ok {
			if prose.Len() == 0 {
				proseStart = lineNumber
			}
			flushProse()
			language := ""
			if fields := strings.Fields(info); len(fields) > 0 {
				language = strings.ToLower(fields[0])
			}
			fenceChar, fenceLength, fenceInfo = marker, length, info
			fenceStart = lineNumber
			codeFence = language == "tei" || language == "tei-notebook"
			continue
		}
		trimmed := strings.TrimSpace(line)
		if !titleSet && strings.HasPrefix(trimmed, "# ") {
			notebook.Title = strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
			titleSet = true
		}
		if prose.Len() == 0 {
			proseStart = lineNumber
		}
		prose.WriteString(line)
		prose.WriteByte('\n')
	}
	if fenceChar != 0 {
		return nil, fmt.Errorf("notebook line %d: unterminated %q fence", fenceStart, strings.Repeat(string(fenceChar), fenceLength))
	}
	flushProse()
	if len(notebook.Cells) == 0 {
		return nil, fmt.Errorf("notebook has no content")
	}
	return notebook, nil
}

// openFence recognises an opening fence. A fence is three or more backticks or
// tildes after at most three spaces; four or more spaces are an indented code
// block and stay prose. The info string is the rest of the line.
func openFence(line string) (info string, marker byte, length int, ok bool) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > 3 || indent >= len(line) {
		return "", 0, 0, false
	}
	trimmed := line[indent:]
	marker = trimmed[0]
	if marker != '`' && marker != '~' {
		return "", 0, 0, false
	}
	length = 0
	for length < len(trimmed) && trimmed[length] == marker {
		length++
	}
	if length < 3 {
		return "", 0, 0, false
	}
	return strings.TrimSpace(trimmed[length:]), marker, length, true
}

// isFenceClose reports whether a line closes the open fence. Markdown allows a
// closing fence to be longer than its opener; it must carry no info string.
func isFenceClose(trimmed string, marker byte, length int) bool {
	run := 0
	for run < len(trimmed) && trimmed[run] == marker {
		run++
	}
	if run < length {
		return false
	}
	return strings.TrimSpace(trimmed[run:]) == ""
}

// CodeCells returns only the executed cells, in order. A caller that runs a
// document uses this rather than filtering again at each site.
func (n *Notebook) CodeCells() []Cell {
	var cells []Cell
	for _, cell := range n.Cells {
		if cell.Kind == CellCode {
			cells = append(cells, cell)
		}
	}
	return cells
}
