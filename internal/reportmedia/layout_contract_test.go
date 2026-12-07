package reportmedia_test

import (
	"testing"

	"tei/internal/reportmedia"
)

// contractDocument is a document whose chapters and terms a reader could look
// up: two headed sections and one field whose value names the other.
func contractDocument() reportmedia.Document {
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

// One layout run answers the chapter numbers, the page numbers and the term
// index. A caller that wanted all three used to run the layout three times,
// and three runs could disagree if the document changed between them.
func TestLayoutContractAnswersAllThreeFromOneRun(t *testing.T) {
	contract, err := reportmedia.LayoutContractOf(contractDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(contract.Numbering.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(contract.Numbering.Chapters))
	}
	if contract.Numbering.Chapters[0].Heading != "Header" ||
		contract.Numbering.Chapters[1].Heading != "Detail" {
		t.Fatalf("chapters = %+v", contract.Numbering.Chapters)
	}
	if len(contract.Index) == 0 {
		t.Fatal("the contract carries no index")
	}
}

// The chapter numbers in the contract and the pages the index reports agree:
// the page a chapter starts on is a page the index lists for that chapter's
// own heading.
func TestLayoutContractChapterPagesAgreeWithTheIndex(t *testing.T) {
	contract, err := reportmedia.LayoutContractOf(contractDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	indexOf := func(term string) map[int]bool {
		pages := map[int]bool{}
		for _, entry := range contract.Index {
			if entry.Term == term {
				for _, page := range entry.Pages {
					pages[page] = true
				}
			}
		}
		return pages
	}
	for _, chapter := range contract.Numbering.Chapters {
		pages := indexOf(chapter.Heading)
		if !pages[chapter.Page] {
			t.Fatalf("the chapter %q starts on page %d, but the index lists it on %v",
				chapter.Heading, chapter.Page, pages)
		}
	}
}

// A continuation carries through the one run: the chapters of the next volume
// continue from the previous one, and the index is still the next volume's own.
func TestLayoutContractCarriesAContinuation(t *testing.T) {
	prior := reportmedia.BookContinuation{Series: "sales.manual", PreviousChapter: 5, PreviousPages: 40}
	contract, err := reportmedia.LayoutContractOf(continuationDocument(), reportmedia.PDFOptions{Book: true}, &prior)
	if err != nil {
		t.Fatal(err)
	}
	if len(contract.Numbering.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(contract.Numbering.Chapters))
	}
	if contract.Numbering.Chapters[0].Number != 6 {
		t.Fatalf("the first chapter is %d, want 6", contract.Numbering.Chapters[0].Number)
	}
	if len(contract.Index) == 0 {
		t.Fatal("the continuation carries no index")
	}
}

// The contract is computed from the document, so the same document with the
// same options yields the same contract twice.
func TestLayoutContractIsDeterministic(t *testing.T) {
	first, err := reportmedia.LayoutContractOf(contractDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := reportmedia.LayoutContractOf(contractDocument(), reportmedia.PDFOptions{Book: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Numbering.Pages != second.Numbering.Pages {
		t.Fatalf("pages differ: %d vs %d", first.Numbering.Pages, second.Numbering.Pages)
	}
	if len(first.Chapters()) != len(second.Chapters()) {
		t.Fatalf("chapter counts differ: %d vs %d", len(first.Chapters()), len(second.Chapters()))
	}
	for i := range first.Numbering.Chapters {
		if first.Numbering.Chapters[i] != second.Numbering.Chapters[i] {
			t.Fatalf("chapter %d differs: %+v vs %+v",
				i, first.Numbering.Chapters[i], second.Numbering.Chapters[i])
		}
	}
	if len(first.Index) != len(second.Index) {
		t.Fatalf("index sizes differ: %d vs %d", len(first.Index), len(second.Index))
	}
}
