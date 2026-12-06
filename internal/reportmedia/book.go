package reportmedia

// The book numbering contract gives a report rendered as a book the two
// numbers a reader of a book expects: a chapter number for each section and a
// page number for each sheet.
//
// The numbers are not decoration. A reader who quotes a section by number, or
// who is told "see page 7", needs the same numbers from every medium the
// report was rendered into. So the numbering is computed once, from the
// document, and every renderer that wants it uses the same answer.

// BookNumbering is the numbering of a document rendered as a book.
type BookNumbering struct {
	// Chapters holds one entry per section with a heading, in the order the
	// document states them. A section without a heading is not a chapter and
	// has no entry.
	Chapters []BookChapter `json:"chapters,omitempty"`
	// Pages is the number of pages the book occupies.
	Pages int `json:"pages"`
}

// BookChapter is one numbered section of a book.
type BookChapter struct {
	// Number starts at 1 and follows the document's order. It is not the
	// section's index in a filtered list: a document with two unheaded sections
	// between two headed ones numbers the headed ones 1 and 2.
	Number int `json:"number"`
	// Heading is the section's heading.
	Heading string `json:"heading"`
	// Page is the page the section starts on, counted from the first page of
	// the book (the cover), so the numbers the contents page prints and the
	// numbers a viewer prints at the foot of the page agree.
	Page int `json:"page"`
}

// BookNumberingOf computes the numbering of a document laid out as a book.
//
// The chapter numbers follow the document's order. The page numbers are the
// ones the PDF layout records, so the contents page and the printed page foot
// carry the same numbers.
func BookNumberingOf(document Document, sectionPages map[string]int, pages int) BookNumbering {
	numbering := BookNumbering{Pages: pages}
	number := 0
	for _, section := range document.Sections {
		if section.Heading == "" {
			continue
		}
		number++
		numbering.Chapters = append(numbering.Chapters, BookChapter{
			Number:  number,
			Heading: section.Heading,
			Page:    sectionPages[section.Heading],
		})
	}
	return numbering
}

// ChapterHeading returns the heading a section carries when it is numbered: the
// number, then the heading. A section with no heading is returned unchanged.
func ChapterHeading(number int, heading string) string {
	if heading == "" {
		return heading
	}
	return itoa(number) + ". " + heading
}

// itoa formats a small non-negative number. It is here so the numbering does
// not pull a formatting package into the document's own contract.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
