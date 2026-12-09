package reportmedia

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// PDF renders the document as a PDF file.
//
// The writer is deliberately small and standard-library only, so the bytes are
// reproducible: no timestamps, no document ID that changes between runs, and
// the same document yields the same file. What it can print is narrower than
// what XLSX can carry: it uses the standard Helvetica faces with WinAnsi
// encoding, so text outside ASCII is refused with ErrUnsupportedCharacter
// rather than replaced. A Japanese label therefore stops the render instead of
// appearing as a row of question marks.
//
// The widths used to wrap and to size the table are Helvetica's own advance
// widths for the regular face. Bold text is measured with the regular widths,
// so a bold line may wrap slightly early; that is a layout approximation, not a
// claim about the final typesetter.
const (
	pdfPageWidth  = 595.28
	pdfPageHeight = 841.89
	pdfMargin     = 48.0
	pdfLeading    = 14.0
	pdfFontSize   = 10.0
)

// builtinPDFFace names the Helvetica, Helvetica-Bold, and Helvetica-Oblique family.
const builtinPDFFace = "Helvetica"

func effectiveFontName(font *embeddedFont) string {
	name := sanitizeFontName(font.Name)
	if name == "" {
		return "TEIEmbeddedFont"
	}
	return name
}

// PDFOptions selects the layout. The zero value is one report: title, sections,
// footer, page numbers. Book adds a title page and a table of contents with the
// page each section starts on, which is what makes the same document a booklet
// rather than a single sheet.
type PDFOptions struct {
	Book bool
	// Landscape widens the page for wide tables. It is a layout choice, not a
	// change to the document.
	Landscape bool
	// Font is a TrueType font program the caller supplies, used for every
	// character the built-in faces cannot encode. TEI does not bundle a font and
	// does not read one from the operating system by itself: a font is a licensed
	// asset, so the caller chooses it and answers for its terms. When Font is
	// empty, text outside the built-in faces is refused as before.
	Font []byte
}

// PDF renders the document with the default layout.
func PDF(document Document) ([]byte, error) { return PDFWithOptions(document, PDFOptions{}) }

// PDFWithOptions renders the document.
func PDFWithOptions(document Document, options PDFOptions) ([]byte, error) {
	bytes, _, err := pdfWithOptionsFace(document, options)
	return bytes, err
}

func pdfWithOptionsFace(document Document, options PDFOptions) ([]byte, string, error) {
	if err := document.Validate(); err != nil {
		return nil, "", err
	}
	width, height := pdfPageWidth, pdfPageHeight
	if options.Landscape {
		width, height = height, width
	}
	layout := newPDFLayout(width, height)
	face := builtinPDFFace
	if len(options.Font) > 0 {
		font, err := trueTypeFont(options.Font)
		if err != nil {
			return nil, "", err
		}
		layout.font = font
		face = effectiveFontName(font)
	}
	if options.Book {
		layout.cover(document)
	}
	tocPages := 0
	if options.Book {
		tocPages = layout.tableOfContentsPageCount(document)
	}
	startPage := 1
	if options.Book {
		startPage = 2 + tocPages
	}
	sectionPages := layout.body(document, startPage)
	if options.Book {
		// The index is laid before the contents is written, so the contents
		// can name the page the index starts on. The file's page order is
		// unchanged: the pages the contents reserves are held apart from the
		// page list, and the assembly inserts them after the cover.
		layout.writeIndexPage(document, tocPages)
		layout.writeTableOfContents(document, sectionPages, tocPages)
		layout.writeColophon(document)
	}
	bytes, err := layout.bytes(document)
	return bytes, face, err
}

type pdfText struct {
	x, y   float64
	size   float64
	bold   bool
	italic bool
	text   string
}

type pdfLine struct {
	x1, y1, x2, y2 float64
	width          float64
}

type pdfPage struct {
	texts []pdfText
	lines []pdfLine
}

type pdfLayout struct {
	width, height float64
	page          *pdfPage
	pages         []*pdfPage
	y             float64
	// tocs holds the pages the contents reserves, in the order the reader
	// sees them. The layout lays them after the body and the index, so the
	// contents can name the pages those carry; the assembly holds them apart
	// from the page list and inserts them after the cover.
	tocs       []*pdfPage
	tocEntries []tocEntry
	// indexStart is the reader position the first index page takes, when
	// writeIndexPage laid one; 0 when it laid none. The contents' Index line
	// names the page the index starts on with it.
	indexStart int
	// font is the caller-supplied face, when one was supplied. It is nil for the
	// built-in Latin faces, which is the default and needs no font program.
	font *embeddedFont
}

type tocEntry struct {
	heading string
	page    int
}

func newPDFLayout(width, height float64) *pdfLayout {
	layout := &pdfLayout{width: width, height: height}
	layout.newPage()
	return layout
}

func (l *pdfLayout) newPage() {
	l.page = &pdfPage{}
	l.pages = append(l.pages, l.page)
	l.y = l.height - pdfMargin
}

func (l *pdfLayout) ensureSpace(needed float64) {
	if l.y-needed < pdfMargin+pdfLeading {
		l.newPage()
	}
}

func (l *pdfLayout) text(x, y, size float64, bold, italic bool, text string) {
	l.page.texts = append(l.page.texts, pdfText{x: x, y: y, size: size, bold: bold, italic: italic, text: text})
}

func (l *pdfLayout) line(x1, y1, x2, y2 float64) {
	l.page.lines = append(l.page.lines, pdfLine{x1: x1, y1: y1, x2: x2, y2: y2, width: 0.5})
}

func (l *pdfLayout) available() float64 { return l.width - 2*pdfMargin }

// measure returns the width of text at size, in points, using the face that will
// draw it. Measuring with one face and drawing with another is how a report ends
// up wrapping or truncating in the wrong place, so the two go through one call.
func (l *pdfLayout) measure(text string, size float64) float64 {
	if l.font != nil {
		return l.font.Measure(text) * size
	}
	return textWidth(text, size)
}

// wrap breaks text into lines that fit width, measured with the page's face.
func (l *pdfLayout) wrap(text string, width, size float64) []string {
	return wrapWith(text, width, func(candidate string) float64 { return l.measure(candidate, size) })
}

// truncateTo cuts text to width, measured with the page's face.
func (l *pdfLayout) truncateTo(text string, width, size float64) string {
	return truncateWith(text, width, func(candidate string) float64 { return l.measure(candidate, size) })
}

// cover writes a title page.
func (l *pdfLayout) cover(document Document) {
	l.y = l.height * 0.62
	l.text(pdfMargin, l.y, 24, true, false, document.Title)
	l.y -= 32
	l.text(pdfMargin, l.y, 12, false, false, document.Source.Application+" / "+document.Source.Kind)
	if document.Source.SemanticFingerprint != "" {
		l.y -= 18
		l.text(pdfMargin, l.y, 9, false, false, "semantics "+document.Source.SemanticFingerprint)
	}
	l.newPage()
}

// writeIndexPage lays the book's index: the terms the body carries and the
// pages a reader finds them on.
//
// tocPages is the number of pages the contents reserves. The pages the index
// names are reader positions, counted from the cover: the pages the contents
// reserves sit between the cover and the body, so every body page shifts by
// them. A body that produces no terms lays no index page, and the contents
// then has no Index line to name.
func (l *pdfLayout) writeIndexPage(document Document, tocPages int) {
	entries := BookIndexOf(document, l.bodyTexts())
	if len(entries) == 0 {
		return
	}
	// A body page's reader position is the cover, the pages the contents
	// reserves, and the page's place in the body.
	offset := 1 + tocPages
	// The contents' Index line, when the book carries one, names the page the
	// index starts on: the reader position the first index page takes, which
	// is one past the pages the file will hold before it — the cover, the
	// pages the contents reserves, and the body.
	l.indexStart = offset + len(l.pages)
	l.newPage()
	l.text(pdfMargin, l.y, 16, true, false, "Index")
	l.y -= 24
	for _, entry := range entries {
		pages := make([]string, len(entry.Pages))
		for i, page := range entry.Pages {
			pages[i] = strconv.Itoa(page + offset)
		}
		for _, line := range l.wrap(entry.Term+" "+strings.Join(pages, ", "), l.available(), pdfFontSize) {
			l.ensureSpace(pdfLeading)
			l.text(pdfMargin, l.y, pdfFontSize, false, false, line)
			l.y -= pdfLeading
		}
	}
}

// writeColophon appends the book's colophon: the page that says what the book
// was made from.
//
// A reader who is handed a printed book has no way to open the file it came
// from, so the colophon repeats the facts a later reader needs to know which
// revision of the meaning the book was rendered from, and which layout asset
// and face were used. It is the last page, so it does not disturb the page
// numbers the contents promised.
func (l *pdfLayout) writeColophon(document Document) {
	l.newPage()
	l.y = l.height * 0.7
	l.text(pdfMargin, l.y, 12, true, false, "Colophon")
	l.y -= 20
	for _, line := range colophonLines(document) {
		for _, wrapped := range l.wrap(line, l.available(), pdfFontSize) {
			l.text(pdfMargin, l.y, pdfFontSize, false, false, wrapped)
			l.y -= pdfLeading
		}
	}
}

// colophonLines lists the facts the colophon carries, in the order a reader
// asks for them: what it is, which meaning, which layout, which face. A fact
// the document does not carry is left out rather than filled with a default.
func colophonLines(document Document) []string {
	var lines []string
	lines = append(lines, "report "+document.Source.Pattern)
	lines = append(lines, "application "+document.Source.Application)
	if document.Source.SemanticFingerprint != "" {
		lines = append(lines, "rendered from meaning "+document.Source.SemanticFingerprint)
	}
	if template := document.Source.Template; template != nil {
		line := "layout " + template.Name
		if template.Fingerprint != "" {
			line += " " + template.Fingerprint
		}
		lines = append(lines, line)
	}
	if document.Source.PrintTemplate != "" && document.Source.Template == nil {
		lines = append(lines, "layout "+document.Source.PrintTemplate+" (declared, no asset)")
	}
	return lines
}

func (l *pdfLayout) tableOfContentsPageCount(document Document) int {
	entries := 0
	for _, section := range document.Sections {
		if section.Heading != "" {
			entries++
		}
	}
	if entries == 0 {
		return 0
	}
	perPage := int((l.height - 2*pdfMargin) / pdfLeading)
	if perPage <= 0 {
		return 1
	}
	return (entries + perPage - 1) / perPage
}

// writeTableOfContents fills the pages reserved for the contents. They were
// counted before the body was laid out, so the page numbers the body recorded
// stay correct. When the body laid an index, the contents closes with the
// Index line: the word in place of a numbered heading, and the page the index
// starts on.
//
// The reserved pages are filled in order, at most perPage entry lines each:
// the "Contents" title occupies the first page's head, and a continuation page
// of the same contents carries no repeated title. The Index line, when the
// book carries one, is the last entry and flows onto the last page. A contents
// that fits one page fills one page, as the single-page layout always did.
func (l *pdfLayout) writeTableOfContents(document Document, sectionPages map[string]int, pages int) {
	if pages == 0 {
		return
	}
	perPage := int((l.height - 2*pdfMargin) / pdfLeading)
	if perPage <= 0 {
		perPage = 1
	}
	// The numbering is computed once, from the document, and the contents and
	// the body both use it: a reader who quotes "2. Header" and a reader who
	// reads the contents page see the same text.
	numbering := BookNumberingOf(document, sectionPages, pages)
	// The entry lines the contents carries, in reading order: every chapter,
	// then the Index line when the body laid one.
	type tocLine struct {
		heading string
		number  string
	}
	lines := make([]tocLine, 0, len(numbering.Chapters)+1)
	for _, chapter := range numbering.Chapters {
		lines = append(lines, tocLine{heading: ChapterHeading(chapter.Number, chapter.Heading), number: strconv.Itoa(chapter.Page)})
	}
	if l.indexStart > 0 {
		// The index closes the contents when the body laid one: the word takes
		// the place of a numbered heading, and the number is the page the
		// reader finds the index on.
		lines = append(lines, tocLine{heading: "Index", number: strconv.Itoa(l.indexStart)})
	}
	l.tocs = make([]*pdfPage, 0, pages)
	previous := l.page
	entry := 0
	for filled := 0; filled < pages; filled++ {
		toc := &pdfPage{}
		l.tocs = append(l.tocs, toc)
		l.page = toc
		l.y = l.height - pdfMargin
		if filled == 0 {
			// The contents title occupies the first page's head; a
			// continuation page carries no repeated title.
			l.text(pdfMargin, l.y, 16, true, false, "Contents")
			l.y -= 24
		}
		// Every page but the last holds at most perPage entry lines, the
		// count the reservation spent, and the next page carries what
		// spilled. The last page takes whatever remains, so a line the
		// reservation counted — the Index line included — is never left
		// undrawn, and a contents that fits one page fills that one page
		// exactly as the single-page layout always did.
		limit := perPage
		if filled == pages-1 {
			limit = len(lines) - entry
		}
		for count := 0; count < limit && entry < len(lines); count++ {
			l.text(pdfMargin, l.y, pdfFontSize, false, false, lines[entry].heading)
			l.text(l.width-pdfMargin-l.measure(lines[entry].number, pdfFontSize), l.y, pdfFontSize, false, false, lines[entry].number)
			l.y -= pdfLeading
			entry++
		}
	}
	l.page = previous
}

// body lays the document out from startPage and returns the page each section
// heading starts on.
//
// The page a heading lands on is counted from the layout's own page list, but
// the list already holds the cover page when the book layout is in use. The
// body's first page is therefore not the first entry; bodyStart is its index.
// Counting from len(l.pages) alone would number every section one page late in
// the book layout, which the contents page would then print as a wrong page.
func (l *pdfLayout) body(document Document, startPage int) map[string]int {
	sectionPages := map[string]int{}
	bodyStart := len(l.pages)

	l.text(pdfMargin, l.y, 16, true, false, document.Title)
	l.y -= 22
	l.text(pdfMargin, l.y, 9, false, false, document.Source.Application+" / "+document.Source.Pattern+" / "+document.Source.Kind)
	l.y -= 10
	if document.Source.SemanticFingerprint != "" {
		l.text(pdfMargin, l.y, 9, false, false, "semantics "+document.Source.SemanticFingerprint)
		l.y -= 10
	}
	// The template asset the report was rendered from. Its fingerprint, not its
	// name, is what identifies the layout: the same name can point at different
	// bytes after the asset is edited.
	if template := document.Source.Template; template != nil {
		line := "template " + template.Name
		if template.Fingerprint != "" {
			line += " " + template.Fingerprint
		}
		l.text(pdfMargin, l.y, 9, false, false, line)
		l.y -= 10
	}
	l.y -= 8

	// The chapter numbers follow the document's order and are shared with the
	// contents page, so a reader who quotes "2. Header" and a reader who reads
	// the contents page see the same text.
	numbering := BookNumberingOf(document, sectionPages, 0)
	chapterOf := make(map[string]int, len(numbering.Chapters))
	for _, chapter := range numbering.Chapters {
		chapterOf[chapter.Heading] = chapter.Number
	}
	for _, section := range document.Sections {
		if section.Heading != "" {
			l.ensureSpace(2 * pdfLeading)
			if _, seen := sectionPages[section.Heading]; !seen {
				sectionPages[section.Heading] = startPage + len(l.pages) - bodyStart
			}
			l.text(pdfMargin, l.y, 12, true, false, ChapterHeading(chapterOf[section.Heading], section.Heading))
			l.y -= pdfLeading + 2
		}
		for _, field := range section.Fields {
			label := field.Label
			value := field.Value.Display()
			for _, line := range l.wrap(label+": "+value, l.available(), pdfFontSize) {
				l.ensureSpace(pdfLeading)
				l.text(pdfMargin, l.y, pdfFontSize, false, false, line)
				l.y -= pdfLeading
			}
		}
		if section.Table != nil {
			l.table(section.Table)
		}
		for _, note := range section.Notes {
			for _, line := range l.wrap(note, l.available(), pdfFontSize) {
				l.ensureSpace(pdfLeading)
				l.text(pdfMargin, l.y, pdfFontSize-1, false, true, line)
				l.y -= pdfLeading
			}
		}
		l.y -= 6
	}
	return sectionPages
}

// table lays out the grid. The declared page break decides where a new page
// starts inside the grid, and repeat-header decides whether the column names are
// drawn again on it; both are the Pattern's declarations, not a guess from row
// heights.
func (l *pdfLayout) table(table *Table) {
	widths := l.tableWidths(table, l.available())
	rowHeight := pdfLeading
	// drawHeader draws the column names and returns the height it consumed. The
	// caller decides whether there is room for it plus a row, so the header is
	// never drawn at the bottom of a page with no row under it.
	drawHeader := func() float64 {
		height := rowHeight
		x := pdfMargin
		for i, column := range table.Columns {
			for _, line := range l.wrap(column, widths[i]-4, pdfFontSize) {
				l.text(x+2, l.y, pdfFontSize, true, false, line)
				l.y -= rowHeight
				height += rowHeight
			}
			x += widths[i]
		}
		x = pdfMargin
		for i := range table.Columns {
			x += widths[i]
			l.line(x, l.y+rowHeight, x, l.y+rowHeight-2)
		}
		return height
	}
	drawHeader()
	l.line(pdfMargin, l.y+rowHeight-2, pdfMargin+sum(widths), l.y+rowHeight-2)
	for i, row := range table.Rows {
		// The declared break decides where a new page starts inside the grid.
		// The grid also has to start a page when the current one runs out of
		// room; that break behaves like the declared one with respect to the
		// header, so a page that asks for a repeated header always gets it. A
		// continuation page that drew no header would print rows with no column
		// names, which is exactly what repeat-header exists to prevent.
		declaredBreak := table.PageBreak != nil && table.PageBreak.Rows > 0 && i > 0 && i%table.PageBreak.Rows == 0
		outOfRoom := l.y-rowHeight < pdfMargin+pdfLeading
		if declaredBreak || outOfRoom {
			l.newPage()
			if table.RepeatHeader {
				drawHeader()
			}
		}
		x := pdfMargin
		for j, cell := range row {
			if j >= len(widths) {
				break
			}
			l.text(x+2, l.y, pdfFontSize, false, false, l.truncateTo(cell.Display(), widths[j]-4, pdfFontSize))
			x += widths[j]
		}
		l.y -= rowHeight
	}
	if len(table.Columns) > 0 {
		l.line(pdfMargin, l.y+rowHeight-4, pdfMargin+sum(widths), l.y+rowHeight-4)
	}
}

func (l *pdfLayout) tableWidths(table *Table, available float64) []float64 {
	widths := make([]float64, len(table.Columns))
	total := 0.0
	for i, column := range table.Columns {
		width := l.measure(column, pdfFontSize) + 8
		for _, row := range table.Rows {
			if i >= len(row) {
				continue
			}
			if candidate := l.measure(row[i].Display(), pdfFontSize) + 8; candidate > width {
				width = candidate
			}
		}
		if width > available/2 {
			width = available / 2
		}
		widths[i] = width
		total += width
	}
	if total <= available || total == 0 {
		return widths
	}
	scale := available / total
	for i := range widths {
		widths[i] *= scale
	}
	return widths
}

func sum(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total
}

// truncateWith cuts text that does not fit a cell, measuring with measure. It
// cuts at a character boundary and marks the cut, so a shortened value is
// visible as shortened.
func truncateWith(text string, width float64, measure func(string) float64) string {
	if measure(text) <= width {
		return text
	}
	runes := []rune(text)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		if measure(string(runes)+"…") <= width {
			return string(runes) + "…"
		}
	}
	return ""
}

// wrapWith breaks text into lines that fit width, measuring with measure. Text
// without spaces — Japanese, for one — is broken between characters rather than
// allowed to overflow, because a report that silently runs off the page is worse
// than one that breaks mid-word.
func wrapWith(text string, width float64, measure func(string) float64) []string {
	if text == "" {
		return []string{""}
	}
	words := strings.Split(text, " ")
	var lines []string
	current := ""
	for _, word := range words {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if measure(candidate) <= width {
			current = candidate
			continue
		}
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
		for measure(word) > width && len([]rune(word)) > 1 {
			runes := []rune(word)
			cut := len(runes) - 1
			for cut > 1 && measure(string(runes[:cut])) > width {
				cut--
			}
			lines = append(lines, string(runes[:cut]))
			word = string(runes[cut:])
		}
		current = word
	}
	if current != "" || len(lines) == 0 {
		lines = append(lines, current)
	}
	return lines
}

// helveticaWidths holds the advance width of each printable ASCII character in
// the standard Helvetica face, in 1000ths of an em, indexed from 0x20.
var helveticaWidths = [95]int{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556,
	1015, 667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778,
	667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556,
	333, 556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556,
	556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
}

// winAnsiRunes maps the printable characters outside ASCII that the WinAnsi
// encoding carries to their single-byte codes. The range is what the standard
// faces can draw without an embedded font, so it is the whole of what the PDF
// writer may print: anything not here is refused rather than replaced.
//
// U+2014 (em dash) is in this table because the document uses it as the marker
// for a cell no value was fetched for. Dropping it would either lose the marker
// or force the marker to change between media, and a report has to say the same
// thing in every medium it is printed to.
var winAnsiRunes = map[rune]byte{
	'—': 0x97, // em dash
	'–': 0x96, // en dash
	'‘': 0x91, '’': 0x92, '“': 0x93, '”': 0x94,
	'•': 0x95, '…': 0x85,
	'€': 0x80, '†': 0x86, '‡': 0x87, '‰': 0x89, '‹': 0x8b, '›': 0x9b,
	'™': 0x99, 'Š': 0x8a, 'š': 0x9a, 'Ž': 0x8e, 'ž': 0x9e, 'Ÿ': 0x9f,
	'ƒ': 0x83, 'ˆ': 0x88, '˜': 0x98,
	'¢': 0xa2, '£': 0xa3, '¤': 0xa4, '¥': 0xa5, '¦': 0xa6, '§': 0xa7,
	'¨': 0xa8, '©': 0xa9, 'ª': 0xaa, '«': 0xab, '¬': 0xac, '®': 0xae,
	'¯': 0xaf, '°': 0xb0, '±': 0xb1, '²': 0xb2, '³': 0xb3, '´': 0xb4,
	'µ': 0xb5, '¶': 0xb6, '·': 0xb7, '¸': 0xb8, '¹': 0xb9, 'º': 0xba,
	'»': 0xbb, '¼': 0xbc, '½': 0xbd, '¾': 0xbe, '¿': 0xbf,
	'×': 0xd7, '÷': 0xf7, 'Ð': 0xd0, 'Þ': 0xde, 'ß': 0xdf, 'ð': 0xf0, 'þ': 0xfe,
}

// textWidth measures text with Helvetica's advance widths. A character outside
// the encodable set is refused by the renderer before drawing, so the fallback
// width only affects a diagnostic.
func textWidth(text string, size float64) float64 {
	total := 0.0
	for _, r := range text {
		width := 556
		if r >= 0x20 && r <= 0x7e {
			width = helveticaWidths[r-0x20]
		}
		total += float64(width) * size / 1000
	}
	return total
}

// pdfString encodes text as a PDF literal string and refuses a character the
// chosen encoding cannot carry.
func pdfString(text string) (string, error) {
	var out strings.Builder
	out.WriteByte('(')
	for _, r := range text {
		switch {
		case r == '\\':
			out.WriteString(`\\`)
		case r == '(':
			out.WriteString(`\(`)
		case r == ')':
			out.WriteString(`\)`)
		case r >= 0x20 && r <= 0x7e:
			out.WriteByte(byte(r))
		default:
			if code, known := winAnsiRunes[r]; known {
				// An escaped octal byte keeps the literal string readable and
				// avoids relying on the raw byte surviving an editor.
				fmt.Fprintf(&out, `\%03o`, code)
				continue
			}
			return "", fmt.Errorf("%w: %q (U+%04X) in %q", ErrUnsupportedCharacter, r, r, clip(text))
		}
	}
	out.WriteByte(')')
	return out.String(), nil
}

func clip(text string) string {
	if len(text) > 40 {
		return text[:40] + "..."
	}
	return text
}

// bytes assembles the PDF. The trailer carries a document ID derived from the
// content, so two runs over the same document agree and a changed document does
// not.
func (l *pdfLayout) bytes(document Document) ([]byte, error) {
	type object struct {
		body string
	}
	var objects []string
	add := func(body string) int {
		objects = append(objects, body)
		return len(objects)
	}

	// Reserve the catalog and page tree, filled once the page objects exist.
	objects = append(objects, "", "")
	catalog := 1
	pageTree := 2
	fontRegular := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	fontBold := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	fontItalic := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Oblique /Encoding /WinAnsiEncoding >>")
	_ = fontItalic
	// An embedded font adds four objects. The first is the font file; it is
	// written before the others, so the descriptor's /FontFile2 1 0 R is a
	// reference to an object that already exists.
	embedded := 0
	if l.font != nil {
		for _, body := range fontObjects(l.font) {
			id := add(body)
			if embedded == 0 {
				embedded = id
			}
		}
	}

	// The contents pages were reserved before the body, so the page order in
	// the file is cover, the contents' pages in order, body.
	ordered := make([]*pdfPage, 0, len(l.pages)+len(l.tocs))
	if len(l.tocs) > 0 {
		ordered = append(ordered, l.pages[0])
		ordered = append(ordered, l.tocs...)
		ordered = append(ordered, l.pages[1:]...)
	} else {
		ordered = append(ordered, l.pages...)
	}
	total := len(ordered)
	pageIDs := make([]int, 0, total)
	for i, page := range ordered {
		stream, err := pageStream(page, i+1, total, document, l.font)
		if err != nil {
			return nil, err
		}
		contentID := add(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
		fontResources := fmt.Sprintf("/F1 %d 0 R /F2 %d 0 R /F3 %d 0 R", fontRegular, fontBold, fontItalic)
		if embedded != 0 {
			fontResources += fmt.Sprintf(" /F4 %d 0 R", embedded)
		}
		pageID := add(fmt.Sprintf(
			"<< /Type /Page /Parent %d 0 R /MediaBox [0 0 %.2f %.2f] "+
				"/Resources << /Font << %s >> >> /Contents %d 0 R >>",
			pageTree, l.width, l.height, fontResources, contentID))
		pageIDs = append(pageIDs, pageID)
	}

	kids := make([]string, 0, len(pageIDs))
	for _, id := range pageIDs {
		kids = append(kids, fmt.Sprintf("%d 0 R", id))
	}
	objects[pageTree-1] = fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pageIDs), strings.Join(kids, " "))
	objects[catalog-1] = fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pageTree)

	var out bytes.Buffer
	out.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects))
	for i, body := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(objects)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", offset)
	}
	id := documentID(document, ordered)
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, catalog, id, id, xref)
	return out.Bytes(), nil
}

// documentID derives the file ID from the pages' text, so the same document
// produces the same ID on every run and a changed document produces another.
func documentID(document Document, pages []*pdfPage) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%s\n%s\n%s\n", document.SchemaVersion, document.Source.Pattern, document.Source.SemanticFingerprint)
	for _, page := range pages {
		for _, text := range page.texts {
			fmt.Fprintf(hash, "%.2f %.2f %s\n", text.x, text.y, text.text)
		}
	}
	return hex.EncodeToString(hash.Sum(nil))[:32]
}

// pageStream draws one page. The footer carries the source pattern and the page
// number, so a sheet separated from the file can still say where it came from.
func pageStream(page *pdfPage, number, total int, document Document, font *embeddedFont) (string, error) {
	var out strings.Builder
	for _, line := range page.lines {
		fmt.Fprintf(&out, "%.2f w %.2f %.2f m %.2f %.2f l S\n", line.width, line.x1, line.y1, line.x2, line.y2)
	}
	for _, text := range page.texts {
		encoded, err := drawString(text.text, font)
		if err != nil {
			return "", err
		}
		if font != nil {
			// Identity-H addresses glyphs, so one font serves bold and regular:
			// the face that was supplied is the face that is drawn.
			fmt.Fprintf(&out, "BT /F4 %.2f Tf %.2f %.2f Td <%s> Tj ET\n", text.size, text.x, text.y, encoded)
			continue
		}
		name := "F1"
		if text.bold {
			name = "F2"
		}
		if text.italic {
			name = "F3"
		}
		fmt.Fprintf(&out, "BT /%s %.2f Tf %.2f %.2f Td %s Tj ET\n", name, text.size, text.x, text.y, encoded)
	}
	footer := document.Source.Pattern + "  " + strconv.Itoa(number) + " / " + strconv.Itoa(total)
	encoded, err := drawString(footer, font)
	if err != nil {
		return "", err
	}
	if font != nil {
		fmt.Fprintf(&out, "BT /F4 8 Tf %.2f 24 Td <%s> Tj ET\n", pdfMargin, encoded)
		return out.String(), nil
	}
	fmt.Fprintf(&out, "BT /F1 8 Tf %.2f 24 Td %s Tj ET\n", pdfMargin, encoded)
	return out.String(), nil
}
