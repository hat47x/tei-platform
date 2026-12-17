package dslsurface

import (
	"fmt"
	"strconv"
	"strings"
)

// Read parses the paren-elided surface. A physical line is one form:
//
//   - its first token is the head symbol,
//   - further tokens on the same line are the inline arguments,
//   - following lines indented more deeply are the block children,
//   - parentheses, brackets and braces may replace indentation for one group.
//
// A ':' is a word separator, not a keyword marker. This keeps `rule id:` and
// `rule id` the same form, and it keeps `subject: x` and `:subject x` the same
// pair. Strings keep their quotes; numbers, true/false and nil/null are
// recognised by their text. Everything else is a symbol.
func Read(src []byte) ([]Form, error) {
	return readSource("", src)
}

// ReadFile reads one file's bytes and preserves the caller-provided path on
// every source form. It does not normalize or guess a path.
func ReadFile(path string, src []byte) ([]Form, error) {
	if strings.HasSuffix(path, ".md") {
		return ReadMarkdownFile(path, string(src))
	}
	return readSource(path, src)
}

func readSource(path string, src []byte) ([]Form, error) {
	// A UTF-8 BOM is not part of the first symbol. The product lexer keeps
	// offsets anchored to the BOM; this reference drops the three bytes, so a
	// span it reports is relative to the decoded text.
	if len(src) >= 3 && src[0] == 0xEF && src[1] == 0xBB && src[2] == 0xBF {
		src = src[3:]
	}
	lines := splitLines(src)
	unfolded, unfoldDiags := unfoldMultiLineGroups(lines)
	if len(unfoldDiags) > 0 {
		stampDiagnosticFile(unfoldDiags, path)
		return nil, &Diagnostics{Items: unfoldDiags}
	}
	forms, diags := readLines(unfolded)
	if len(diags) > 0 {
		stampDiagnosticFile(diags, path)
		return nil, &Diagnostics{Items: diags}
	}
	stampFormFile(forms, path)
	return forms, nil
}

func stampDiagnosticFile(diagnostics []Diagnostic, path string) {
	if path == "" {
		return
	}
	for i := range diagnostics {
		diagnostics[i].File = path
	}
}

func stampFormFile(forms []Form, path string) {
	if path == "" {
		return
	}
	for i := range forms {
		forms[i].File = path
		stampFormFile(forms[i].Children, path)
	}
}

type physicalLine struct {
	line   int
	offset int
	text   []byte
}

func splitLines(src []byte) []physicalLine {
	var out []physicalLine
	start := 0
	line := 1
	for i := 0; i <= len(src); i++ {
		if i == len(src) || src[i] == '\n' {
			body := src[start:i]
			if len(body) > 0 && body[len(body)-1] == '\r' {
				body = body[:len(body)-1]
			}
			out = append(out, physicalLine{line: line, offset: start, text: body})
			line++
			start = i + 1
		}
	}
	return out
}

type sourceLine struct {
	indent int
	line   int
	start  int
	end    int
	items  []Form
}

func readLines(lines []physicalLine) ([]Form, []Diagnostic) {
	var diags []Diagnostic
	var kept []sourceLine

	for _, pl := range lines {
		indent, ok, d := measureIndent(pl)
		if d != nil {
			diags = append(diags, *d)
		}
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(string(pl.text))
		if trimmed == "" || strings.HasPrefix(trimmed, ";") {
			continue
		}

		items, inlineDiags := scanLine(pl)
		if len(inlineDiags) > 0 {
			diags = append(diags, inlineDiags...)
			continue
		}
		if len(items) == 0 {
			continue
		}
		sl := sourceLine{indent: indent, line: pl.line, start: items[0].Span.Start, end: items[len(items)-1].Span.End, items: items}
		kept = append(kept, sl)
	}

	if len(diags) > 0 {
		return nil, diags
	}

	i := 0
	forms := buildBlock(kept, &i, 0)
	// A source that starts with indented declarations would otherwise be
	// silently accepted as top-level forms. Refuse it: the surface has one
	// top level, and a stray indent says the author expected a parent.
	for _, f := range forms {
		if f.Indent > 0 {
			diags = append(diags, errAt(f, "E_INDENT", "top-level form is indented %d columns; the surface has one top level", f.Indent))
		}
	}
	if len(diags) > 0 {
		return nil, diags
	}
	return forms, nil
}

func measureIndent(pl physicalLine) (int, bool, *Diagnostic) {
	indent := 0
	for _, c := range pl.text {
		switch c {
		case ' ':
			indent++
		case '\t':
			return 0, false, &Diagnostic{Code: "E_TAB", Message: "tab character in indentation; columns are counted in spaces", Line: pl.line, Col: indent + 1}
		default:
			return indent, true, nil
		}
	}
	return indent, true, nil
}

// scanLine lexes one physical line and assembles its inline items. A group
// opened on this line must also close on it; multi-line groups are written by
// indenting instead, so an unclosed group is a refusal with its position.
func scanLine(pl physicalLine) ([]Form, []Diagnostic) {
	var toks []lineToken
	var diags []Diagnostic
	line := pl.text
	base := pl.offset

	i := 0
	col := 1
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == ':':
			i++
			col++
		case c == ';':
			i = len(line)
		case c == '"':
			s, n, ok := scanString(line[i:])
			if !ok {
				diags = append(diags, Diagnostic{Code: "E_STRING", Message: "unterminated string", Line: pl.line, Col: col})
				i = len(line)
				continue
			}
			toks = append(toks, lineToken{kind: tokAtom, form: Form{Kind: FormString, Text: s, Line: pl.line, Col: col, Span: Span{Start: base + i, End: base + i + n}}})
			i += n
			col += n
		case c == '(' || c == '[' || c == '{':
			toks = append(toks, lineToken{kind: tokOpen, open: c, start: base + i, end: base + i + 1, line: pl.line, col: col})
			i++
			col++
		case c == ')' || c == ']' || c == '}':
			toks = append(toks, lineToken{kind: tokClose, open: c, start: base + i, end: base + i + 1, line: pl.line, col: col})
			i++
			col++
		default:
			start := i
			for i < len(line) {
				d := line[i]
				if d == ' ' || d == '\t' || d == ':' || d == ';' || d == '(' || d == ')' || d == '[' || d == ']' || d == '{' || d == '}' || d == '"' {
					break
				}
				i++
			}
			text := string(line[start:i])
			form := classifyToken(text, pl.line, col, Span{Start: base + start, End: base + i})
			col += i - start
			toks = append(toks, lineToken{kind: tokAtom, form: form})
		}
	}

	if len(diags) > 0 {
		return nil, diags
	}

	idx := 0
	items, parseDiags := parseTokens(toks, &idx, 0)
	if len(parseDiags) > 0 {
		return nil, parseDiags
	}
	return items, nil
}

type tokenKind uint8

const (
	tokAtom tokenKind = iota
	tokOpen
	tokClose
)

type lineToken struct {
	kind  tokenKind
	form  Form
	open  byte
	start int
	end   int
	line  int
	col   int
}

func parseTokens(toks []lineToken, idx *int, closing byte) ([]Form, []Diagnostic) {
	var items []Form
	var diags []Diagnostic
	for *idx < len(toks) {
		t := toks[*idx]
		switch t.kind {
		case tokClose:
			if closing != 0 && closerFor(closing) == t.open {
				*idx++
				return items, diags
			}
			diags = append(diags, Diagnostic{Code: "E_UNEXPECTED_CLOSE", Message: fmt.Sprintf("unexpected closing %q", string(t.open)), Line: t.line, Col: t.col})
			*idx++
		case tokOpen:
			open := t.open
			*idx++
			children, d := parseTokens(toks, idx, open)
			if len(d) > 0 {
				diags = append(diags, d...)
			}
			// The closing token, when present, was consumed by the recursive
			// call. Its end position is the end of the last token consumed.
			end := t.end
			if *idx-1 >= 0 && *idx-1 < len(toks) {
				end = toks[*idx-1].end
			}
			kind := FormList
			switch open {
			case '[':
				kind = FormVector
			case '{':
				kind = FormMap
			}
			items = append(items, Form{Kind: kind, Children: children, Inline: len(children), Line: t.line, Col: t.col, Span: Span{Start: t.start, End: end}, Delim: open})
		default:
			items = append(items, t.form)
			*idx++
		}
	}
	if closing != 0 {
		diags = append(diags, Diagnostic{Code: "E_UNCLOSED", Message: fmt.Sprintf("unclosed %q group", string(closing)), Line: toks[len(toks)-1].line, Col: toks[len(toks)-1].col})
	}
	return items, diags
}

func closerFor(open byte) byte {
	switch open {
	case '(':
		return ')'
	case '[':
		return ']'
	case '{':
		return '}'
	}
	return 0
}

func classifyToken(text string, line, col int, span Span) Form {
	f := Form{Text: text, Line: line, Col: col, Span: span}
	switch text {
	case "true", "false":
		f.Kind = FormTruth
		return f
	case "nil", "null":
		f.Kind = FormNil
		f.Text = ""
		return f
	}
	if isNumberLiteral(text) {
		f.Kind = FormNumber
		return f
	}
	f.Kind = FormSymbol
	return f
}

func isNumberLiteral(text string) bool {
	if text == "" {
		return false
	}
	c := text[0]
	if !(c >= '0' && c <= '9') && c != '-' && c != '+' {
		return false
	}
	// A date such as 2026-01-01 parses as a symbol so that quoted calendar
	// values and bare ones are not silently conflated. Only a pure numeric
	// spelling becomes a number form.
	if strings.Count(text, "-") > 1 || (strings.Count(text, "-") == 1 && c != '-') {
		return false
	}
	_, err := strconv.ParseFloat(text, 64)
	return err == nil
}

func scanString(rest []byte) (string, int, bool) {
	var b strings.Builder
	i := 1
	for i < len(rest) {
		c := rest[i]
		switch c {
		case '"':
			return b.String(), i + 1, true
		case '\\':
			if i+1 >= len(rest) {
				return "", 0, false
			}
			switch rest[i+1] {
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte('\\')
				b.WriteByte(rest[i+1])
			}
			i += 2
		default:
			b.WriteByte(c)
			i++
		}
	}
	return "", 0, false
}

func buildBlock(lines []sourceLine, idx *int, minIndent int) []Form {
	var out []Form
	for *idx < len(lines) {
		l := lines[*idx]
		if l.indent < minIndent {
			break
		}
		form := lineForm(l)
		*idx++
		children := buildBlock(lines, idx, l.indent+1)
		if len(children) > 0 {
			form.Children = append(form.Children, children...)
			if end := children[len(children)-1].Span.End; end > form.Span.End {
				form.Span.End = end
			}
		}
		out = append(out, form)
	}
	return out
}

func lineForm(l sourceLine) Form {
	if len(l.items) == 1 && len(l.items[0].Children) > 0 {
		return l.items[0]
	}
	return Form{
		Kind:     FormList,
		Children: l.items,
		Inline:   len(l.items),
		Line:     l.line,
		Col:      l.items[0].Col,
		Span:     Span{Start: l.start, End: l.end},
		Indent:   l.indent,
	}
}
