package okf

import "strings"

// markdownFence tracks top-level Markdown code fences. A closing line uses
// the opening marker, at least its length, and no text after the markers.
type markdownFence struct {
	marker byte
	length int
}

// consume returns whether to skip the line and, for an opening line, its info.
func (f *markdownFence) consume(line string) (skip, opened bool, info string) {
	content := strings.TrimLeft(line, " ")
	if len(line)-len(content) > 3 || len(content) < 3 || (content[0] != '`' && content[0] != '~') {
		return f.length != 0, false, ""
	}
	marker := content[0]
	n := 1
	for n < len(content) && content[n] == marker {
		n++
	}
	suffix := content[n:]
	if f.length != 0 {
		if marker == f.marker && n >= f.length && strings.Trim(suffix, " \t\r") == "" {
			*f = markdownFence{}
		}
		return true, false, ""
	}
	if n < 3 || (marker == '`' && strings.IndexByte(suffix, marker) != -1) {
		return false, false, ""
	}
	f.marker, f.length = marker, n
	return true, true, strings.TrimSpace(suffix)
}
