package reportmedia

// pdfFlattener runs the PDF layout without writing a file, so a caller that
// needs the page-level text — the index, or any other page-level contract — can
// ask the layout rather than parse the bytes it produced.
type pdfFlattener struct {
	layout *pdfLayout
}

func newPDFFlattener() *pdfFlattener {
	width, height := pdfPageWidth, pdfPageHeight
	return &pdfFlattener{layout: newPDFLayout(width, height)}
}

// flatten lays the document out and keeps the pages. It is the same layout the
// PDF writer runs, so the pages the index sees are the pages the reader gets.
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
	f.layout.body(document, startPage)
	return nil
}
