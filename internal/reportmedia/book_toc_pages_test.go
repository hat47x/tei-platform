package reportmedia_test

import (
	"fmt"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// tocPagesDocument is a book with more headed sections than one contents page
// carries: sixty headed sections, each with a field so the body carries text a
// reader and an index can look up. One contents page holds 53 entry lines, so
// the contents reserves two pages and the last chapters spill onto the second.
func tocPagesDocument() reportmedia.Document {
	document := reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "paged",
		Source:        reportmedia.Source{Pattern: "p"},
	}
	for i := 1; i <= 60; i++ {
		document.Sections = append(document.Sections, reportmedia.Section{
			Heading: fmt.Sprintf("Section %d", i),
			Fields: []reportmedia.Field{
				{Label: "Report", Value: reportmedia.Value(fmt.Sprintf("summary %d", i))},
			},
		})
	}
	return document
}

// contentsPageNumber reads the page number the contents prints for a row,
// across the pages the contents spans. A row lives on exactly one of them.
func contentsPageNumber(t *testing.T, contents [][]byte, entry string) int {
	t.Helper()
	for _, page := range contents {
		text := pdfTextOfPage(t, page)
		if !strings.Contains(text, entry) {
			continue
		}
		return pageNumberNextTo(t, text, entry)
	}
	t.Fatalf("the contents has no row for %q", entry)
	return 0
}

// lineAt reports the position a line takes in the lines a page draws, and
// whether the page draws it at all.
func lineAt(lines []string, line string) int {
	for i, candidate := range lines {
		if candidate == line {
			return i
		}
	}
	return -1
}

// A book whose contents reserves two pages lays the contents across both: the
// first carries the title, the second carries the entries that spilled — a
// chapter beyond the first page's capacity appears there with its number, the
// Index line closes it, and the body starts after the two.
func TestTheContentsSpillsAcrossThePagesItReserves(t *testing.T) {
	document := tocPagesDocument()
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) < 6 {
		t.Fatalf("the book has %d pages, want cover + two contents + body + index + colophon", len(pages))
	}
	// The first contents page opens with the title and holds the entries the
	// first page's capacity admits.
	if first := pageLines(t, pages[1]); len(first) == 0 || first[0] != "Contents" {
		t.Fatalf("the first contents page does not open with the title:\n%s", pdfTextOfPage(t, pages[1]))
	}
	// The second contents page is a continuation of the same contents: no
	// repeated title, and the spilled entries are on it with their numbers.
	second := pageLines(t, pages[2])
	if len(second) == 0 {
		t.Fatal("the second contents page drew no text")
	}
	if lineAt(second, "Contents") >= 0 {
		t.Fatalf("the second contents page repeats the title:\n%s", pdfTextOfPage(t, pages[2]))
	}
	spilled := reportmedia.ChapterHeading(54, "Section 54")
	if second[0] != spilled {
		t.Fatalf("the second contents page opens with %q, want the spilled entry %q", second[0], spilled)
	}
	last := reportmedia.ChapterHeading(60, "Section 60")
	if lineAt(second, last) < 0 {
		t.Fatalf("the second contents page does not carry the last chapter %q:\n%s", last, pdfTextOfPage(t, pages[2]))
	}
	for _, entry := range []string{spilled, last} {
		if number := contentsPageNumber(t, pages[1:3], entry); number <= 0 {
			t.Fatalf("the spilled entry %q prints no page number", entry)
		}
	}
	// The Index line is the last entry of the contents, so it is on the
	// second page, after the spilled chapters.
	index := lineAt(second, "Index")
	if index < lineAt(second, last) {
		t.Fatalf("the Index line does not follow the spilled chapters:\n%s", pdfTextOfPage(t, pages[2]))
	}
	// The feet print the reader positions the reservation promised: the
	// contents occupies 2 and 3, and the body starts after them.
	if foot := footNumber(t, pages[1]); foot != 2 {
		t.Fatalf("the first contents page's foot says %d, want 2", foot)
	}
	if foot := footNumber(t, pages[2]); foot != 3 {
		t.Fatalf("the second contents page's foot says %d, want 3", foot)
	}
	if body := pageLines(t, pages[3]); lineAt(body, reportmedia.ChapterHeading(1, "Section 1")) < 0 {
		t.Fatalf("the body does not start after the two contents pages:\n%s", pdfTextOfPage(t, pages[3]))
	}
	if lastPage := pageLines(t, pages[len(pages)-1]); len(lastPage) == 0 || lastPage[0] != "Colophon" {
		t.Fatalf("the colophon is not the last page:\n%s", pdfTextOfPage(t, pages[len(pages)-1]))
	}
}

// For every chapter entry the contents prints, the page it names carries that
// chapter's heading in its foot-numbered position — on a contents that spans
// two pages, where a reader follows a row printed on the continuation page as
// often as one printed on the first.
func TestTheContentsNumbersAgreeWithTheFeetForAMultiPageContents(t *testing.T) {
	document := tocPagesDocument()
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	// The body starts after the cover and the two contents pages; the index
	// and the colophon close the book.
	const bodyStart = 1 + 2
	for i := 1; i <= 60; i++ {
		chapter := reportmedia.ChapterHeading(i, fmt.Sprintf("Section %d", i))
		printed := contentsPageNumber(t, pages[1:bodyStart], chapter)
		foot := 0
		for _, page := range pages[bodyStart : len(pages)-1] {
			if lineAt(pageLines(t, page), chapter) < 0 {
				continue
			}
			foot = footNumber(t, page)
			break
		}
		if foot == 0 {
			t.Fatalf("no body page carries the chapter %q", chapter)
		}
		if printed != foot {
			t.Fatalf("the contents says %q starts on page %d, the foot of that page says %d",
				chapter, printed, foot)
		}
	}
}

// PageTexts answers the same pages the file holds, contents pages included:
// the same count, and the same first text on every page. The second contents
// page's first text is a spilled chapter entry, not a body heading — a
// flattening that held only the first contents page would call the spilled
// entries a body page and point a reader at the wrong text.
func TestPageTextsMatchTheFileForAMultiPageContents(t *testing.T) {
	document := tocPagesDocument()
	options := reportmedia.PDFOptions{Book: true}
	texts, err := reportmedia.PageTexts(document, options)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := reportmedia.PDFWithOptions(document, options)
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(texts) != len(pages) {
		t.Fatalf("text pages = %d, PDF pages = %d", len(texts), len(pages))
	}
	for i := range pages {
		lines := pageLines(t, pages[i])
		if len(texts[i]) == 0 || len(lines) == 0 {
			t.Fatalf("page %d drew no text", i+1)
		}
		if texts[i][0] != lines[0] {
			t.Fatalf("page %d opens with %q in the file and %q in the texts",
				i+1, lines[0], texts[i][0])
		}
	}
	if texts[1][0] != "Contents" {
		t.Fatalf("the first contents page opens with %q, want Contents", texts[1][0])
	}
	// The second contents page is the continuation: its first text is the
	// entry that spilled, with its number.
	spilled := reportmedia.ChapterHeading(54, "Section 54")
	if texts[2][0] != spilled {
		t.Fatalf("the second contents page opens with %q, want the spilled entry %q", texts[2][0], spilled)
	}
	if number := pageNumberNextTo(t, strings.Join(texts[2], "\n"), spilled); number <= 0 {
		t.Fatalf("the spilled entry %q prints no page number in the texts", spilled)
	}
}

// The plan counts the pages the file holds, contents pages included. A plan
// that counted one contents page would promise a book two pages shorter than
// the file it is issued from.
func TestPlanLayoutCountsThePagesOfAMultiPageContents(t *testing.T) {
	document := tocPagesDocument()
	options := reportmedia.PDFOptions{Book: true}
	plan, err := reportmedia.PlanLayout(document, options, nil)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := reportmedia.PDFWithOptions(document, options)
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(pdfPages(t, rendered)); plan.Pages != pages {
		t.Fatalf("plan = %d, PDF = %d", plan.Pages, pages)
	}
	// The contents the plan predicts is the contents the file lays: every
	// chapter the contract names starts on a page the file holds after the
	// two contents pages.
	contract, err := reportmedia.LayoutContractOf(document, options, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(contract.Numbering.Chapters) != 60 {
		t.Fatalf("chapters = %d, want 60", len(contract.Numbering.Chapters))
	}
	for _, chapter := range contract.Numbering.Chapters {
		if chapter.Page < 4 || chapter.Page > plan.Pages {
			t.Fatalf("the contract puts %q on page %d, outside the %d pages the file holds",
				chapter.Heading, chapter.Page, plan.Pages)
		}
	}
}
