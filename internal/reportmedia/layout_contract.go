package reportmedia

import (
	"strings"
)

// The layout contract is the one place that knows how a document turns into a
// numbered book: which chapters it has, which page each starts on, and which
// terms appear on which pages.
//
// Before this contract the three answers lived in three functions, each taking
// its own slice of the layout: BookNumberingOf took the section pages,
// BookIndexOf took the page texts, and the PDF layout computed both again when
// it wrote the file. A caller that wanted all three had to run the layout three
// times, and three runs could disagree if the document changed between them.
//
// LayoutContractOf runs the layout once and answers all three from the same
// run, so the contents page, the body's headings, and the index cannot disagree
// about where a chapter or a term is.

// LayoutContract is the numbering and the index of one document laid out as a
// book.
type LayoutContract struct {
	// Numbering is the chapter and page numbering of the book.
	Numbering BookNumbering `json:"numbering"`
	// Index lists every term and the pages it appears on.
	Index []BookIndexEntry `json:"index,omitempty"`
}

// LayoutContractOf lays the document out once and answers the chapter numbers,
// the page numbers and the term index from that one run.
//
// The prior continuation, when given, continues the chapter sequence from the
// volume before this one.
//
// The run lays the contents' reserved pages exactly as the renderer does, so
// the contract's numbers agree with the feet and the file's page order for a
// contents of any page count.
func LayoutContractOf(document Document, options PDFOptions, prior *BookContinuation) (LayoutContract, error) {
	texts, body, tocPages, err := pageTextsBreakdown(document, options)
	if err != nil {
		return LayoutContract{}, err
	}
	pages := len(texts)
	sectionPages := sectionPagesOf(document, body)
	offset := 0
	if options.Book {
		// The body's pages follow the cover and every page the contents
		// reserves, so a body page's reader position is the cover, the
		// reserved contents pages, and the page's place in the body.
		offset = 1 + tocPages
		for heading, page := range sectionPages {
			sectionPages[heading] = page + offset
		}
	}
	numbering := BookNumberingOf(document, sectionPages, pages)
	if prior != nil {
		numbering = ContinueFrom(document, sectionPages, pages, *prior)
	}
	index := BookIndexOf(document, body)
	if options.Book {
		for i := range index {
			for j := range index[i].Pages {
				index[i].Pages[j] += offset
			}
		}
	}
	return LayoutContract{
		Numbering: numbering,
		Index:     index,
	}, nil
}

// sectionPagesOf finds the page each headed section starts on, from the page
// texts the layout produced. A section starts on the first page whose text
// carries its heading.
func sectionPagesOf(document Document, texts [][]string) map[string]int {
	pages := make(map[string]int)
	for _, section := range document.Sections {
		if section.Heading == "" {
			continue
		}
		for i, page := range texts {
			for _, line := range page {
				if strings.Contains(line, section.Heading) {
					pages[section.Heading] = i + 1
					break
				}
			}
			if _, seen := pages[section.Heading]; seen {
				break
			}
		}
	}
	return pages
}

// Chapters returns the numbered chapters of the contract, so a test can walk
// them without reaching into the numbering's own field.
func (c LayoutContract) Chapters() []BookChapter { return c.Numbering.Chapters }
