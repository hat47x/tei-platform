package dslsurface

import (
	"bytes"
	"fmt"
	"strings"
)

// unfoldMultiLineGroups turns a bracket group that spans physical lines into
// the indentation the rest of the reader already understands:
//
//	data OrderLine [
//	   attribute quantity std.integer
//	]
//
// becomes `data OrderLine` followed by the interior lines as its children.
// One level is supported: a group opened inside another multi-line group is
// refused rather than half-unfolded. Brackets inside strings and comments do
// not count.
func unfoldMultiLineGroups(lines []physicalLine) ([]physicalLine, []Diagnostic) {
	var out []physicalLine
	var diags []Diagnostic
	for i := 0; i < len(lines); i++ {
		pl := lines[i]
		opens, closes, commentAt := bracketPositions(pl.text)
		_ = commentAt
		if len(opens) == 0 || len(opens)-len(closes) != 1 {
			out = append(out, pl)
			continue
		}
		lastOpen := opens[len(opens)-1]
		if lastOpen < lastBracketPosition(pl.text) {
			out = append(out, pl)
			continue
		}
		if !onlySpaceAfter(pl.text, lastOpen+1, commentAt) {
			out = append(out, pl)
			continue
		}
		openerIndent, ok, d := measureIndent(pl)
		if d != nil || !ok {
			out = append(out, pl)
			continue
		}
		prefix := pl.text[:lastOpen]
		if trimmed := strings.TrimSpace(string(prefix)); trimmed != "" {
			op := pl
			op.text = prefix
			out = append(out, op)
		}

		depth := 1
		closed := false
		for j := i + 1; j < len(lines); j++ {
			inner := lines[j]
			opens, closes, innerComment := bracketPositions(inner.text)
			depth += len(opens)
			depth -= len(closes)
			if depth < 0 {
				diags = append(diags, Diagnostic{Code: "E_MULTILINE_CLOSE", Message: "a multi-line bracket group closes more brackets than it opened", Line: inner.line, Col: 1})
				return nil, diags
			}
			if depth == 0 {
				// The closing bracket must be the last thing on the line; a
				// token after it belongs to a different form and is refused
				// rather than guessed at.
				last := lastBracketPosition(inner.text)
				if last >= 0 && !onlySpaceAfter(inner.text, last+1, innerComment) {
					diags = append(diags, Diagnostic{Code: "E_MULTILINE_CLOSE", Message: "a multi-line bracket group must close at the end of its line", Line: inner.line, Col: last + 1})
					return nil, diags
				}
				closed = true
				i = j
				break
			}
			if depth > 1 {
				diags = append(diags, Diagnostic{Code: "E_MULTILINE_NESTED", Message: "a multi-line bracket group cannot open another multi-line group", Line: inner.line, Col: 1})
				return nil, diags
			}
			// The interior is read as a child block: keep the author's
			// indentation when it is deeper than the opener, otherwise give it
			// one so buildBlock attaches it.
			adjusted := inner
			if indentOf(inner.text) <= openerIndent {
				adjusted.text = append(bytes.Repeat([]byte{' '}, openerIndent+2), bytes.TrimSpace(inner.text)...)
			} else if !hasIndent(inner.text) && strings.TrimSpace(string(inner.text)) != "" {
				adjusted.text = append(bytes.Repeat([]byte{' '}, openerIndent+2), bytes.TrimSpace(inner.text)...)
			}
			out = append(out, adjusted)
		}
		if !closed {
			diags = append(diags, Diagnostic{Code: "E_UNCLOSED", Message: fmt.Sprintf("unclosed %q group", string(pl.text[lastOpen])), Line: pl.line, Col: lastOpen + 1})
			return nil, diags
		}
	}
	if len(diags) > 0 {
		return nil, diags
	}
	return out, nil
}

// bracketPositions returns the indices of opening and closing brackets outside
// strings, and the index where a comment starts (len(text) when none).
func bracketPositions(text []byte) (opens, closes []int, commentAt int) {
	commentAt = len(text)
	inString := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case ';':
			commentAt = i
			return opens, closes, commentAt
		case '(', '[', '{':
			opens = append(opens, i)
		case ')', ']', '}':
			closes = append(closes, i)
		}
	}
	return opens, closes, commentAt
}

// lastBracketPosition is the last bracket index in text outside strings and
// comments, or -1.
func lastBracketPosition(text []byte) int {
	last := -1
	opens, closes, commentAt := bracketPositions(text)
	for _, p := range opens {
		if p < commentAt && p > last {
			last = p
		}
	}
	for _, p := range closes {
		if p < commentAt && p > last {
			last = p
		}
	}
	return last
}

func onlySpaceAfter(text []byte, from, commentAt int) bool {
	for i := from; i < len(text) && i < commentAt; i++ {
		if text[i] != ' ' && text[i] != '\t' && text[i] != '\r' {
			return false
		}
	}
	return true
}

func indentOf(text []byte) int {
	n := 0
	for _, c := range text {
		if c == ' ' {
			n++
			continue
		}
		if c == '\t' {
			n += 4
			continue
		}
		break
	}
	return n
}

func hasIndent(text []byte) bool { return indentOf(text) > 0 }
