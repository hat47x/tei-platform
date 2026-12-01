package plancheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// plan/NOW.md is written as one dense paragraph per priority item, and several
// sessions append to the same line. That has already produced doubled bold
// markers (`****動く（実DB）：**`): the emphasis opens twice and closes once, so
// the rest of the paragraph renders as bold and the status words inside it stop
// being readable as a boundary. The line limit check above does not see this, so
// the same damage has been committed and repaired more than once.
//
// This test refuses an emphasis pair that opens twice before it closes: in
// `**text**` the next two asterisks after the opening pair must be a closing
// pair, and `**` must not be followed by another `**` (that is `****`).

// emphasisMisnests returns the byte offsets of each doubled opening marker.
func emphasisMisnests(body string) []int {
	var offsets []int
	for i := 0; i+3 < len(body); i++ {
		// A doubled opening is exactly four asterisks: two to open and two
		// more that open again instead of closing.
		if body[i:i+4] == "****" {
			offsets = append(offsets, i)
			i += 3
		}
	}
	return offsets
}

// TestNowDoesNotOpenItsEmphasisTwice keeps every dense paragraph of NOW.md
// rendering the way its author wrote it. The expectation is the markdown rule
// itself (an opener needs a closer before another opener), not the current
// document's contents.
func TestNowDoesNotOpenItsEmphasisTwice(t *testing.T) {
	raw, err := os.ReadFile(nowDocumentPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	offsets := emphasisMisnests(body)
	if len(offsets) != 0 {
		for _, offset := range offsets {
			line, column := lineAndColumn(body, offset)
			context := body[offset:]
			if len(context) > 60 {
				context = context[:60]
			}
			t.Errorf("%s:%d:%d opens the emphasis twice: %q", nowDocumentPath, line, column, context)
		}
		t.Fatalf("plan/NOW.md opens a bold marker twice at %d place(s); the paragraph after it renders as bold and its status words stop reading as a boundary", len(offsets))
	}
	// The check must not pass on a document that has no emphasis at all: a
	// NOW.md without any `**` would make this test prove nothing.
	if strings.Count(body, "**") == 0 {
		t.Fatal("plan/NOW.md states no emphasis at all, so this test proves nothing about its markers")
	}
	if !regexp.MustCompile(`\*\*[^*\n]{1,40}\*\*`).MatchString(body) {
		t.Fatal("plan/NOW.md holds no complete emphasized phrase, so this test proves nothing about its markers")
	}
}

// lineAndColumn turns a byte offset into a one-based line and column.
func lineAndColumn(body string, offset int) (int, int) {
	line := 1 + strings.Count(body[:offset], "\n")
	column := offset - strings.LastIndex(body[:offset], "\n")
	return line, column
}
