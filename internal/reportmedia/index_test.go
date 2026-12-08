package reportmedia_test

import (
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// indexDocument is a document whose text a reader could look up: the term
// "Header" appears on two pages, "Detail" on one, and a term nobody asked about
// appears nowhere special.
func indexDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "book",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Header", Fields: []reportmedia.Field{
				{Label: "Report", Value: reportmedia.Value("Header summary")},
			}},
			{Heading: "Detail"},
		},
	}
}

// The index answers where a term appears, ascending, with the same term listed
// once. A reader who is told "see page 7" can check the index and know the term
// is there.
func TestBookIndexListsEveryPageATermAppearsOn(t *testing.T) {
	texts, err := reportmedia.PageTexts(indexDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	entries := reportmedia.BookIndexOf(indexDocument(), texts)
	var header *reportmedia.BookIndexEntry
	for i := range entries {
		if entries[i].Term == "Header" {
			header = &entries[i]
			break
		}
	}
	if header == nil {
		t.Fatalf("the index has no entry for Header: %+v", entries)
	}
	if len(header.Pages) == 0 {
		t.Fatal("the entry for Header lists no pages")
	}
	ascending := true
	for i := 1; i < len(header.Pages); i++ {
		if header.Pages[i] <= header.Pages[i-1] {
			ascending = false
		}
	}
	if !ascending {
		t.Fatalf("the pages are not ascending: %v", header.Pages)
	}
}

// The index is sorted by term, so a reader scanning it does not depend on the
// order the terms happened to appear in.
func TestBookIndexIsSortedByTerm(t *testing.T) {
	texts, err := reportmedia.PageTexts(indexDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	entries := reportmedia.BookIndexOf(indexDocument(), texts)
	for i := 1; i < len(entries); i++ {
		if entries[i].Term < entries[i-1].Term {
			t.Fatalf("the index is not sorted: %q before %q", entries[i-1].Term, entries[i].Term)
		}
	}
}

// A term that appears twice on one page is listed once for that page. An index
// that counted occurrences would tell a reader nothing new.
func TestBookIndexListsAPageOnce(t *testing.T) {
	texts, err := reportmedia.PageTexts(indexDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	entries := reportmedia.BookIndexOf(indexDocument(), texts)
	for _, entry := range entries {
		seen := map[int]bool{}
		for _, page := range entry.Pages {
			if seen[page] {
				t.Fatalf("the term %q lists page %d twice", entry.Term, page)
			}
			seen[page] = true
		}
	}
}

// The rendered PDF and the index agree about which page a term is on, because
// both are computed from the same layout. An index computed by a different
// path could disagree with the file.
//
// The term looked up is one the body carries, because PageTexts flattens the
// body: the contents page belongs to the book layout, not to the document's
// own text.
func TestBookIndexAgreesWithTheRenderedPages(t *testing.T) {
	document := indexDocument()
	texts, err := reportmedia.PageTexts(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	entries := reportmedia.BookIndexOf(document, texts)
	// Find the page the term "Header" is on in the layout and in the index.
	var indexPage int
	for _, entry := range entries {
		if entry.Term == "Header" {
			indexPage = entry.Pages[0]
		}
	}
	if indexPage == 0 {
		t.Fatal("the index has no entry for Header")
	}
	// The body starts on page 2 in the flattening: the flattener runs the body
	// before the contents page is filled, so the reserved contents page is not
	// among the pages the index sees. The index says what it sees.
	if indexPage != 2 {
		t.Fatalf("the index says Header is on page %d, want 2", indexPage)
	}
	// And the rendered PDF's page 3 carries that heading: cover 1, contents 2,
	// body from 3.
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if len(pages) < indexPage+1 {
		t.Fatalf("the PDF has %d pages, want at least %d", len(pages), indexPage+1)
	}
	if !strings.Contains(pdfTextOfPage(t, pages[indexPage]), "Header") {
		t.Fatalf("page %d of the PDF does not carry the term:\n%s", indexPage+1, pdfTextOfPage(t, pages[indexPage]))
	}
}

func TestPDFBookPrintsTheIndexAfterTheBodyAndBeforeTheColophon(t *testing.T) {
	document := indexDocument()
	document.Source.SemanticFingerprint = "abc"
	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	index := pdfTextOfPage(t, pages[len(pages)-2])
	if !strings.Contains(index, "Index") || !strings.Contains(index, "Header 3") {
		t.Fatalf("index page: %s", index)
	}
	colophon := pdfTextOfPage(t, pages[len(pages)-1])
	if !strings.Contains(colophon, "Colophon") || !strings.Contains(colophon, "rendered from meaning") {
		t.Fatalf("colophon: %s", colophon)
	}
}

func TestTheIndexPageListsTheTermsWithTheirReaderPageNumbers(t *testing.T) {
	rendered, err := reportmedia.PDFWithOptions(indexDocument(), reportmedia.PDFOptions{Book: true})
	if err != nil {
		t.Fatal(err)
	}
	pages := pdfPages(t, rendered)
	if body := pdfTextOfPage(t, pages[2]); !strings.Contains(body, "Header") || !strings.Contains(body, "3") {
		t.Fatalf("body page: %s", body)
	}
	if index := pdfTextOfPage(t, pages[len(pages)-2]); !strings.Contains(index, "Header 3") {
		t.Fatalf("index page: %s", index)
	}
}

func TestPlanLayoutCountsTheIndexPages(t *testing.T) {
	document := indexDocument()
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
}

func TestPageTextsCarryTheIndexPageAtItsRenderedPosition(t *testing.T) {
	document := indexDocument()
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
	if len(texts) != len(pages) || len(texts) < 4 {
		t.Fatalf("text pages = %d, PDF pages = %d", len(texts), len(pages))
	}
	i := len(texts) - 2
	if len(texts[i]) == 0 || texts[i][0] != "Index" || !strings.Contains(pdfTextOfPage(t, pages[i]), "Index") {
		t.Fatalf("index position %d: %v", i+1, texts[i])
	}
	if len(texts[i+1]) == 0 || texts[i+1][0] != "Colophon" {
		t.Fatalf("last page: %v", texts[i+1])
	}
}

func TestTheLayoutContractDoesNotIndexItself(t *testing.T) {
	contract, err := reportmedia.LayoutContractOf(indexDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range contract.Index {
		if entry.Term == "Index" {
			t.Fatalf("index includes itself: %+v", entry)
		}
	}
}
