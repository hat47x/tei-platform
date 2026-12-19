package okf

import (
	"strings"
)

// bodyLink is one Markdown link found outside a fenced code block.
type bodyLink struct {
	// Text is the link label, kept for presentation only.
	Text string `json:"text"`
	// Target is the destination exactly as written, without any title.
	Target string `json:"target"`
	// Line is the 1-based line inside the document.
	Line int `json:"line"`
	// endByte is the byte immediately after the link on its original line.
	// It is only used internally to associate an index description with this link.
	endByte int
	// ref is the Reader's resolution against the whole bundle file set, set once
	// every file is known; the projection reuses it instead of resolving again.
	ref ResolvedRef
}

// bodyFootnote is one Markdown footnote reference and its matching definition.
type bodyFootnote struct {
	Label string `json:"label"`
	// Uses counts how many times the label is referenced in the body.
	Uses int `json:"uses"`
	// Defined reports whether a matching `[^label]: ...` definition exists.
	Defined bool `json:"defined"`
	Line    int  `json:"line,omitempty"`
}

// bodySection is one top-level heading occurrence.
type bodySection struct {
	Heading string `json:"heading"`
	Line    int
}

// bodyScan is the reader's structural summary of a document body. It exists so a
// consumer does not have to re-parse the Markdown, and so the reader can state
// what it did and did not enumerate.
type bodyScan struct {
	Links     []bodyLink     `json:"-"`
	Footnotes []bodyFootnote `json:"-"`
	Headings  []bodySection  `json:"-"`
	// FencedLanguages records the code fence info strings, so a caller can see
	// which sections carry runnable-looking blocks without the reader executing
	// anything.
	FencedLanguages []string `json:"-"`
	// HasCitationsSection reports a legacy v0.1 `# Citations` body section.
	HasCitationsSection bool `json:"-"`
	// HasComputationSection reports a `# Computation` heading.
	HasComputationSection bool `json:"-"`
}

// markdownLinkPattern and friends are deliberately small: this reader needs the
// link destination and footnote labels of a structural Markdown document, not a
// full CommonMark parser. Anything the small scanner does not recognize is
// reported as not enumerated rather than guessed at.
const (
	markdownLinkOpen  = "]("
	markdownLinkClose = ")"
	footnoteMarker    = "[^"
)

// scanBody extracts links, footnotes, headings and fence languages from the body.
// Text inside fenced code blocks is skipped, matching the conventions in OKF
// v0.2 section 4.2 (structured Markdown, fenced code blocks) and the repository's own
// Markdown checks.
func scanBody(body string, firstLine int) bodyScan {
	var scan bodyScan
	footnoteUses := map[string]int{}
	footnoteDefined := map[string]bool{}
	footnoteLine := map[string]int{}
	var labels, definitions []string

	lines := splitLines(body)
	var fence markdownFence
	// Links are read per paragraph (lines up to a blank line, a fence or a
	// heading), because a code span can cross a line break inside a paragraph.
	var paragraph []string
	paragraphStart := 0
	flush := func() {
		if len(paragraph) == 0 {
			return
		}
		masked := strings.Split(maskCodeSpans(strings.Join(paragraph, "\n")), "\n")
		for k, line := range paragraph {
			scan.Links = append(scan.Links, linksIn(line, maskEscapedBrackets(masked[k]), paragraphStart+k)...)
		}
		paragraph = nil
	}
	for i, raw := range lines {
		lineNumber := firstLine + i
		line := strings.TrimRight(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if skip, opened, info := fence.consume(line); skip {
			flush()
			if opened {
				scan.FencedLanguages = append(scan.FencedLanguages, info)
			}
			continue
		}
		if trimmed == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			flush() // a heading is a block of its own
			level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
			if level == 1 {
				heading := strings.TrimSpace(trimmed[level:])
				scan.Headings = append(scan.Headings, bodySection{Heading: heading, Line: lineNumber})
				switch heading {
				case "Citations":
					scan.HasCitationsSection = true
				case "Computation":
					scan.HasComputationSection = true
				}
			}
		}
		if len(paragraph) == 0 {
			paragraphStart = lineNumber
		}
		paragraph = append(paragraph, line)
		if strings.HasPrefix(trimmed, "#") {
			flush()
		}
		for _, label := range footnoteReferencesInLine(line) {
			footnoteUses[label]++
			if _, ok := footnoteLine[label]; !ok {
				labels = append(labels, label)
				footnoteLine[label] = lineNumber
			}
		}
		if label, ok := footnoteDefinition(line); ok && !footnoteDefined[label] {
			definitions = append(definitions, label)
			footnoteDefined[label] = true
		}
	}

	flush()

	// Keep first-citation order, including ties on a line. Append uncited
	// definitions in source order rather than exposing map iteration order.
	for _, label := range definitions {
		if footnoteUses[label] == 0 {
			labels = append(labels, label)
		}
	}
	scan.Footnotes = make([]bodyFootnote, 0, len(labels))
	for _, label := range labels {
		scan.Footnotes = append(scan.Footnotes, bodyFootnote{
			Label:   label,
			Uses:    footnoteUses[label],
			Defined: footnoteDefined[label],
			Line:    footnoteLine[label],
		})
	}
	return scan
}

// linksInLine finds `[text](target)` pairs on one line. Angle-bracket targets
// are unwrapped; a title in quotes is stripped, and both are recorded as
// normalization the reader performed rather than as a rewrite of the source.
func linksInLine(line string, lineNumber int) []bodyLink {
	return linksIn(line, maskEscapedBrackets(line), lineNumber)
}

// linksIn finds links using masked (same length as line, with code spans and
// escaped brackets blanked) to decide where a link is, and line for its text.
// A "](" with no unescaped "[" before it is not a link.
func linksIn(line, masked string, lineNumber int) []bodyLink {
	var out []bodyLink
	for offset := 0; offset < len(masked); {
		open := strings.Index(masked[offset:], markdownLinkOpen)
		if open < 0 {
			break
		}
		openAt := offset + open
		closeAt := strings.Index(masked[openAt+2:], markdownLinkClose)
		if closeAt < 0 {
			break
		}
		next := openAt + 2 + closeAt + 1
		labelStart := strings.LastIndex(masked[offset:openAt], "[")
		if labelStart < 0 {
			offset = next
			continue
		}
		labelStart += offset
		out = append(out, bodyLink{
			Text:    unescapeMarkdownText(line[labelStart+1 : openAt]),
			Target:  normalizeLinkTarget(line[openAt+2 : openAt+2+closeAt]),
			Line:    lineNumber,
			endByte: next,
		})
		offset = next
	}
	return out
}

// maskCodeSpans blanks every CommonMark code span in a paragraph, keeping line
// breaks so line numbers survive: a run of N backticks opens a span that the next
// run of exactly N backticks closes; a run with no closer is literal text. A
// backtick after a backslash is literal.
// shortcut: this is the code-span rule only, not a CommonMark parser (no HTML
// blocks, link reference definitions or autolinks); move to a real parser if a
// bundle needs those.
func maskCodeSpans(text string) string {
	b := []byte(text)
	run := func(at int) int {
		n := 0
		for at+n < len(b) && b[at+n] == '`' {
			n++
		}
		return n
	}
	for i := 0; i < len(b); {
		if b[i] != '`' || (i > 0 && b[i-1] == '\\') {
			i++
			continue
		}
		n := run(i)
		closeAt := -1
		for k := i + n; k < len(b); {
			if b[k] != '`' {
				k++
				continue
			}
			m := run(k)
			if m == n {
				closeAt = k
				break
			}
			k += m
		}
		if closeAt < 0 {
			i += n
			continue
		}
		for k := i; k < closeAt+n; k++ {
			if b[k] != '\n' {
				b[k] = ' '
			}
		}
		i = closeAt + n
	}
	return string(b)
}

// maskEscapedBrackets blanks `\[` and `\]`, which CommonMark reads as literal
// brackets, so they cannot open or close a link label.
func maskEscapedBrackets(s string) string {
	return strings.NewReplacer(`\[`, "  ", `\]`, "  ").Replace(s)
}

// normalizeLinkTarget strips an optional title and angle brackets. It does not
// resolve or decode anything: the target stays the author's path or URL.
func normalizeLinkTarget(raw string) string {
	target := strings.TrimSpace(raw)
	if strings.HasPrefix(target, "<") {
		if end := strings.Index(target, ">"); end > 0 {
			return target[1:end]
		}
	}
	if index := strings.IndexAny(target, " \t"); index >= 0 {
		target = target[:index]
	}
	return target
}

func unescapeMarkdownText(text string) string {
	replacer := strings.NewReplacer(`\[`, "[", `\]`, "]")
	return replacer.Replace(text)
}

// footnoteReferencesInLine returns the labels of `[^label]` references. A
// definition is excluded, because it also matches the same prefix.
func footnoteReferencesInLine(line string) []string {
	var labels []string
	for offset := 0; offset < len(line); {
		start := strings.Index(line[offset:], footnoteMarker)
		if start < 0 {
			break
		}
		startAt := offset + start
		end := strings.Index(line[startAt+len(footnoteMarker):], "]")
		if end < 0 {
			break
		}
		label := line[startAt+len(footnoteMarker) : startAt+len(footnoteMarker)+end]
		rest := line[startAt+len(footnoteMarker)+end+1:]
		if strings.HasPrefix(rest, ":") {
			offset = startAt + len(footnoteMarker) + end + 1
			continue
		}
		if label != "" {
			labels = append(labels, label)
		}
		offset = startAt + len(footnoteMarker) + end + 1
	}
	return labels
}

// footnoteDefinition returns the label of a `[^label]: ...` definition.
func footnoteDefinition(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(trimmed, footnoteMarker) {
		return "", false
	}
	end := strings.Index(trimmed[len(footnoteMarker):], "]")
	if end <= 0 {
		return "", false
	}
	label := trimmed[len(footnoteMarker) : len(footnoteMarker)+end]
	rest := trimmed[len(footnoteMarker)+end+1:]
	if !strings.HasPrefix(rest, ":") {
		return "", false
	}
	return label, true
}
