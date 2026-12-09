package reportmedia

// pdfFlattener runs the PDF layout without writing a file, so a caller that
// needs the page-level text — the index, or any other page-level contract — can
// ask the layout rather than parse the bytes it produced.
type pdfFlattener struct {
	layout    *pdfLayout
	bodyTexts [][]string
}

func newPDFFlattener() *pdfFlattener {
	width, height := pdfPageWidth, pdfPageHeight
	return &pdfFlattener{layout: newPDFLayout(width, height)}
}

// flatten lays the document out and keeps the pages. It is the same layout the
// PDF writer runs, including the book's own pages (cover, contents, colophon),
// so the pages the index sees are the pages the reader gets and a plan counts
// the same pages the file holds.
func (f *pdfFlattener) flatten(document Document, options PDFOptions) error {
	if err := document.Validate(); err != nil {
		return err
	}
	if options.Landscape {
		f.layout.width, f.layout.height = pdfPageHeight, pdfPageWidth
	}
	if len(options.Font) > 0 {
		font, err := trueTypeFont(options.Font)
		if err != nil {
			return err
		}
		f.layout.font = font
	}
	if options.Book {
		f.layout.cover(document)
	}
	tocPages := 0
	if options.Book {
		tocPages = f.layout.tableOfContentsPageCount(document)
	}
	startPage := 1
	if options.Book {
		startPage = 2 + tocPages
	}
	sectionPages := f.layout.body(document, startPage)
	if options.Book {
		// The same order the renderer runs, so the pages the flattener holds
		// are the pages the file has: the index is laid before the contents is
		// written, and the body texts are taken before the index lays its own
		// pages, so the index does not index itself.
		f.bodyTexts = f.layout.bodyTexts()
		f.layout.writeIndexPage(document, tocPages)
		f.layout.writeTableOfContents(document, sectionPages, tocPages)
		f.layout.writeColophon(document)
	} else {
		f.bodyTexts = pageTexts(f.layout.pages)
	}
	return nil
}

// pages returns the pages the reader holds, in the order the file binds them:
// the cover, every page the contents reserves, then the pages the layout laid
// in order — the body, the index, and the colophon. It is the same order the
// assembly writes, so the pages the index sees and a plan counts are the pages
// the file has.
func (f *pdfFlattener) pages() []*pdfPage {
	l := f.layout
	if len(l.tocs) == 0 {
		return l.pages
	}
	ordered := make([]*pdfPage, 0, len(l.pages)+len(l.tocs))
	ordered = append(ordered, l.pages[0])
	ordered = append(ordered, l.tocs...)
	ordered = append(ordered, l.pages[1:]...)
	return ordered
}

// tocPages is the number of pages the contents reserves, so a caller that
// turns the body's own pages into reader positions shifts by the same count
// the assembly inserts after the cover.
func (f *pdfFlattener) tocPages() int { return len(f.layout.tocs) }
