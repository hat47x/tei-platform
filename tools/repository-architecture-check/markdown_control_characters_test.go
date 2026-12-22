package architecturecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// markdownControlCharacterProblems reports control characters that a writer
// never types into prose. They appear when text holding inline code is passed
// through a PowerShell double-quoted string: a backtick followed by a letter is
// an escape there, so `validate` becomes a vertical tab and "alidate", and
// `browser` becomes a backspace and "rowser". The file then renders without
// the name the reader needed.
//
// Tab and line feed are allowed (tool output quoted in inline code uses tabs).
// A carriage return is allowed only as part of a CRLF line ending, because a
// few tracked files keep that ending; a carriage return inside a line is the
// escape for `r.
func markdownControlCharacterProblems(name string, content []byte) []string {
	var problems []string
	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		for column, r := range line {
			if r == '\t' {
				continue
			}
			if r < 0x20 || r == 0x7f {
				start := column - 20
				if start < 0 {
					start = 0
				}
				end := column + 20
				if end > len(line) {
					end = len(line)
				}
				problems = append(problems, fmt.Sprintf("%s:%d: control character U+%04X near %q", name, i+1, r, line[start:end]))
			}
		}
	}
	return problems
}

func TestTrackedMarkdownHasNoControlCharacters(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := gitLsFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, name := range files {
		if !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			// A tracked file deleted in the working tree is not this check's concern.
			continue
		}
		problems = append(problems, markdownControlCharacterProblems(name, content)...)
	}
	if len(problems) > 0 {
		t.Fatalf("restore the inline code these characters replaced (a PowerShell backtick escape is the usual cause):\n%s", strings.Join(problems, "\n"))
	}
}

func TestMarkdownControlCharacterProblemsNamesTheEscapes(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"vertical tab from backtick-v", "run \x0balidate here\n", 1},
		{"backspace from backtick-b", "\x08rowser_smoke.py\n", 1},
		{"form feed from backtick-f", "\x0cs.Parse\n", 1},
		{"bell from backtick-a", "\x07rchitect\n", 1},
		{"carriage return inside a line", "失敗は \repository-health の\n", 1},
		{"CRLF line ending is allowed", "line one\r\nline two\r\n", 0},
		{"tab is allowed", "`row 1\tanswer \"small\"`\n", 0},
		{"ordinary text", "`validate` の警告\n", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := markdownControlCharacterProblems("x.md", []byte(c.content))
			if len(got) != c.want {
				t.Fatalf("got %d problems, want %d: %v", len(got), c.want, got)
			}
		})
	}
}
