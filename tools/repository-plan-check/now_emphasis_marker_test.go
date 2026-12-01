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

// emphasisUnpaired returns the byte offsets of `**` markers whose partner is
// missing, one marker at a time, in reading order.
//
// The doubled-opening check above only sees `****`. A single stray `**` is
// equally destructive and it is the shape that actually broke this document:
// measured on main at 27ef89d07dd, the road-5 paragraph carried
//
//	#6214 が実DBで固定した**（`TestATruthAndAnyCrossSourceInputIsReadFromRealPostgresRows`）（
//
// which opens an emphasis that never closes. Every `**` after it then pairs
// with the wrong neighbour, so the status words inside the paragraph stop
// reading as a boundary — the same damage `****` causes, from the other side.
//
// The expectation is the markdown rule itself: one paragraph may pair its
// markers any way it likes, but every marker has to have a partner. This counts
// per paragraph, because an unclosed marker in one paragraph must not be
// "closed" by a marker in the next.
func emphasisUnpaired(body string) []int {
	var offsets []int
	base := 0
	for _, paragraph := range strings.Split(body, "\n\n") {
		open := -1
		for i := 0; i+1 < len(paragraph); i++ {
			if paragraph[i] != '*' || paragraph[i+1] != '*' {
				continue
			}
			// A run of three or more is handled by the doubled-opening check, and
			// `*` inside a longer run is not this check's business.
			if (i > 0 && paragraph[i-1] == '*') || (i+2 < len(paragraph) && paragraph[i+2] == '*') {
				continue
			}
			if open < 0 {
				open = base + i
			} else {
				open = -1
			}
		}
		if open >= 0 {
			offsets = append(offsets, open)
		}
		base += len(paragraph) + 2
	}
	return offsets
}

// TestNowPairsEveryEmphasisMarker keeps the document readable when a session
// appends to a paragraph and drops one marker. It is the check that the
// doubled-opening test is not: that one cannot see a lone `**`.
func TestNowPairsEveryEmphasisMarker(t *testing.T) {
	raw, err := os.ReadFile(nowDocumentPath)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	offsets := emphasisUnpaired(body)
	if len(offsets) != 0 {
		for _, offset := range offsets {
			line, column := lineAndColumn(body, offset)
			context := body[offset:]
			if len(context) > 60 {
				context = context[:60]
			}
			t.Errorf("%s:%d:%d leaves an emphasis marker without a partner: %q", nowDocumentPath, line, column, context)
		}
		t.Fatalf("plan/NOW.md leaves %d emphasis marker(s) without a partner; every status word after one renders as bold and stops reading as a boundary", len(offsets))
	}
	// The check has to see markers to prove anything.
	if strings.Count(body, "**") == 0 {
		t.Fatal("plan/NOW.md states no emphasis at all, so this test proves nothing about its markers")
	}
}

// The pairing check has to fail on the shape that actually broke the document.
// Without this, a change that stops the check from reading would still pass:
// an empty offset list reads as "everything is paired".
func TestEmphasisUnpairedFindsTheShapeThatBrokeNow(t *testing.T) {
	const broken = "road 5: #6214 が実DBで固定した**（`TestATruthAndAnyCrossSourceInputIsReadFromRealPostgresRows`）（#6196 が数値の演算子で固定し…）\n"
	if got := emphasisUnpaired(broken); len(got) != 1 {
		t.Fatalf("a lone opening marker was not found: %v", got)
	}
	const paired = "road 5: **動く（実DB）：** #6214 が実DBで固定した（`TestATruth…`）\n"
	if got := emphasisUnpaired(paired); len(got) != 0 {
		t.Fatalf("a paired paragraph was reported as broken: %v", got)
	}
	// A marker in one paragraph cannot close a marker in the next.
	const across = "one **\n\ntwo**\n"
	if got := emphasisUnpaired(across); len(got) != 2 {
		t.Fatalf("markers were paired across a paragraph boundary: %v", got)
	}
}
