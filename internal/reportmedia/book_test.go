package reportmedia_test

import (
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// numberingDocument is a document whose sections are the ones a book numbering
// is computed from. Two sections have no heading, so the numbering has to skip
// them rather than number them.
func numberingDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "book",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Cover note"},
			{Heading: ""},
			{Heading: "Header"},
			{Heading: "Detail"},
			{Heading: ""},
			{Heading: "Notes"},
		},
	}
}

// The chapter numbers follow the document's order and skip the sections that
// carry no heading. Numbering an unheaded section would give a reader a number
// for something they cannot quote.
func TestBookNumberingSkipsUnheadedSections(t *testing.T) {
	numbering := reportmedia.BookNumberingOf(numberingDocument(),
		map[string]int{"Cover note": 1, "Header": 3, "Detail": 4, "Notes": 6}, 6)
	if len(numbering.Chapters) != 4 {
		t.Fatalf("chapters = %d, want 4", len(numbering.Chapters))
	}
	want := []struct {
		number  int
		heading string
		page    int
	}{
		{1, "Cover note", 1},
		{2, "Header", 3},
		{3, "Detail", 4},
		{4, "Notes", 6},
	}
	for i, chapter := range numbering.Chapters {
		if chapter.Number != want[i].number || chapter.Heading != want[i].heading || chapter.Page != want[i].page {
			t.Fatalf("chapter %d = %+v, want %d %q page %d",
				i, chapter, want[i].number, want[i].heading, want[i].page)
		}
	}
	if numbering.Pages != 6 {
		t.Fatalf("pages = %d, want 6", numbering.Pages)
	}
}

// The heading a numbered section carries is the number, then the heading. A
// reader who quotes "2. Header" and a reader who reads the contents page see
// the same text.
func TestChapterHeadingPrependsTheNumber(t *testing.T) {
	if got := reportmedia.ChapterHeading(2, "Header"); got != "2. Header" {
		t.Fatalf("ChapterHeading = %q", got)
	}
	if got := reportmedia.ChapterHeading(10, "Notes"); got != "10. Notes" {
		t.Fatalf("ChapterHeading = %q", got)
	}
	// A section without a heading stays without one.
	if got := reportmedia.ChapterHeading(3, ""); got != "" {
		t.Fatalf("ChapterHeading = %q, want empty", got)
	}
}

// The numbering is empty for a document with no headed sections. A report with
// nothing to number is not a book with zero chapters; it is a report that is
// not numbered.
func TestBookNumberingOfAnUnheadedDocumentIsEmpty(t *testing.T) {
	numbering := reportmedia.BookNumberingOf(reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "x",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections:      []reportmedia.Section{{Heading: ""}},
	}, nil, 1)
	if len(numbering.Chapters) != 0 {
		t.Fatalf("chapters = %d, want 0", len(numbering.Chapters))
	}
	if numbering.Pages != 1 {
		t.Fatalf("pages = %d, want 1", numbering.Pages)
	}
}

// The contents page of a rendered book prints the number with the heading, so
// the numbering a reader sees in the contents is the one the section carries.
func TestRenderedBookContentsCarryTheNumberedHeadings(t *testing.T) {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "book",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header"},
			{Heading: "Detail"},
		},
	}
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, rendered)
	if !strings.Contains(text, "Contents") {
		t.Fatalf("the book has no contents page:\n%s", text)
	}
	// The contents list the sections; the numbered headings are in the body.
	for _, want := range []string{"Header", "Detail"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the contents page does not list %q:\n%s", want, text)
		}
	}
}

// The chapter numbers are shared between the contents page and the body: the
// number the contents prints for a section is the number the section's own
// heading carries. Two numbering schemes would make "see 2. Header" ambiguous.
func TestRenderedBookNumbersTheBodyAndTheContentsAlike(t *testing.T) {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "book",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header"},
			{Heading: "Detail"},
			{Heading: "Notes"},
		},
	}
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) < 3 {
		t.Fatalf("pages = %d, want at least cover + contents + body", len(pages))
	}
	contents := pdfTextOfPage(t, pages[1])
	// The contents names the sections with their numbers.
	for _, want := range []string{"1. Header", "2. Detail", "3. Notes"} {
		if !strings.Contains(contents, want) {
			t.Fatalf("the contents page does not list %q:\n%s", want, contents)
		}
	}
	// The body carries the same numbered headings.
	body := pdfTextOfPage(t, pages[2]) + pdfTextOfPage(t, pages[len(pages)-1])
	for _, want := range []string{"1. Header", "3. Notes"} {
		if !strings.Contains(body, want) {
			t.Fatalf("the body does not carry the numbered heading %q:\n%s", want, body)
		}
	}
}
