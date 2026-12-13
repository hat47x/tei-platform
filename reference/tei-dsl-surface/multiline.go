package dslsurface

import (
	"bytes"
	"fmt"
	"strings"
)

// unfoldMultiLineGroups turns bracket groups that span physical lines into the
// indentation the rest of the reader already understands:
//
//	data OrderLine [
//	   attribute quantity std.integer
//	]
//
// becomes `data OrderLine` followed by the interior lines as its children.
// Groups nest: a group opened inside another group is unfolded at one deeper
// indentation. Brackets inside strings and comments do not count.
func unfoldMultiLineGroups(lines []physicalLine) ([]physicalLine, []Diagnostic) {
	var out []physicalLine
	var diags []Diagnostic
	for i := 0; i < len(lines); {
		pl := lines[i]
		if !opensAtEnd(pl.text) {
			out = append(out, pl)
			i++
			continue
		}
		group, groupDiags, closed := unfoldGroup(lines, &i, indentOf(pl.text))
		if len(groupDiags) > 0 {
			diags = append(diags, groupDiags...)
			return nil, diags
		}
		if !closed {
			opens, _, _ := bracketPositions(pl.text)
			diags = append(diags, Diagnostic{Code: "E_UNCLOSED", Message: fmt.Sprintf("unclosed %q group", string(pl.text[opens[len(opens)-1]])), Line: pl.line, Col: opens[len(opens)-1] + 1})
			return nil, diags
		}
		out = append(out, group...)
	}
	return out, nil
}

// unfoldGroup reads the group whose opening line is lines[*i], emits the
// opener's prefix and the interior as child lines at childIndent, and consumes
// the closing line. It returns closed=false at end of input.
func unfoldGroup(lines []physicalLine, i *int, baseIndent int) ([]physicalLine, []Diagnostic, bool) {
	var out []physicalLine
	var diags []Diagnostic
	pl := lines[*i]
	opens, _, _ := bracketPositions(pl.text)
	lastOpen := opens[len(opens)-1]
	prefix := pl.text[:lastOpen]
	if trimmed := strings.TrimSpace(string(prefix)); trimmed != "" {
		out = append(out, physicalLine{line: pl.line, offset: pl.offset, text: prefix})
	}
	*i++

	childIndent := baseIndent + 2
	for *i < len(lines) {
		inner := lines[*i]
		if closesAtEnd(inner.text) {
			*i++
			return out, nil, true
		}
		if opensAtEnd(inner.text) {
			// The nested group opens at this line's end; its opener prefix is
			// itself an interior line.
			child, childDiags, closed := unfoldGroup(lines, i, childIndent)
			if len(childDiags) > 0 {
				return nil, append(diags, childDiags...), false
			}
			if !closed {
				return nil, diags, false
			}
			out = append(out, child...)
			continue
		}
		opens, closes, _ := bracketPositions(inner.text)
		if len(opens) != len(closes) {
			diags = append(diags, Diagnostic{Code: "E_MULTILINE_CLOSE", Message: "a bracket group interior must be balanced; only a closing bracket may close a group", Line: inner.line, Col: 1})
			return nil, diags, false
		}
		adjusted := inner
		if indentOf(inner.text) <= baseIndent {
			adjusted.text = append(bytes.Repeat([]byte{' '}, childIndent), bytes.TrimSpace(inner.text)...)
		}
		out = append(out, adjusted)
		*i++
	}
	return out, nil, false
}

// opensAtEnd reports whether the line ends with one unmatched opening bracket.
func opensAtEnd(text []byte) bool {
	opens, closes, commentAt := bracketPositions(text)
	if len(opens)-len(closes) != 1 || len(opens) == 0 {
		return false
	}
	return onlySpaceAfter(text, opens[len(opens)-1]+1, commentAt)
}

// closesAtEnd reports whether the line is exactly one closing bracket.
func closesAtEnd(text []byte) bool {
	opens, closes, commentAt := bracketPositions(text)
	if len(closes) != 1 || len(opens) != 0 {
		return false
	}
	return onlySpaceAfter(text, closes[0]+1, commentAt)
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
