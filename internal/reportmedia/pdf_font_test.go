package reportmedia_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"tei/internal/applicationview"
	"tei/internal/reportmedia"
)

// japaneseFont returns a TrueType font with Japanese coverage, or nil.
//
// The repository does not bundle a font: a font is a licensed asset, so the
// caller supplies one. These tests therefore read a font from the machine and
// skip when none is present. The skip says the embedding path was not exercised;
// it is not a pass.
func japaneseFont(t *testing.T) []byte {
	t.Helper()
	for _, path := range []string{
		`C:\Windows\Fonts\yumin.ttf`,
		`/usr/share/fonts/truetype/fonts-japanese-gothic.ttf`,
		`/usr/share/fonts/opentype/ipafont-gothic/ipag.ttf`,
	} {
		raw, err := os.ReadFile(path)
		if err == nil && len(raw) > 0 {
			return raw
		}
	}
	t.Skip("no standalone Japanese TrueType font on this machine; the embedded-font PDF path was not exercised")
	return nil
}

// A document whose text is Japanese renders when the caller supplies a face that
// carries it. Without a face the same document is refused, which is the previous
// behaviour and is still the default.
func TestPDFRendersJapaneseWithACallerSuppliedFont(t *testing.T) {
	font := japaneseFont(t)
	document := headerDetailDocument(t)

	// Without a font the built-in faces are used. They carry ASCII, and the
	// adapters' section headings are ASCII, so that path still renders; what it
	// cannot carry is a Japanese value or label, which the refusal test below
	// covers with a Japanese label.
	if _, err := reportmedia.PDF(document); err != nil {
		t.Fatalf("the ASCII headings did not render with the built-in faces: %v", err)
	}

	rendered, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font})
	if err != nil {
		t.Fatalf("a supplied Japanese face did not render: %v", err)
	}
	if !bytes.HasPrefix(rendered, []byte("%PDF-1.7")) || !bytes.HasSuffix(rendered, []byte("%%EOF\n")) {
		t.Fatal("the result is not a PDF file")
	}
	// The font program is embedded, so the file must be far larger than the
	// Latin-only one and must name a CIDFont.
	if len(rendered) < 100000 {
		t.Fatalf("the PDF is %d bytes; an embedded Japanese font makes it much larger", len(rendered))
	}
	text := string(rendered)
	for _, want := range []string{"/FontFile2", "/Identity-H", "/CIDFontType2"} {
		if !strings.Contains(text, want) {
			t.Fatalf("the PDF has no %s entry", want)
		}
	}
}

// The same document and the same face produce the same bytes, so two runs can be
// compared.
func TestPDFWithAFontIsDeterministic(t *testing.T) {
	font := japaneseFont(t)
	document := headerDetailDocument(t)
	first, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font})
	if err != nil {
		t.Fatal(err)
	}
	second, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("two renders of one document with one font produced different bytes")
	}
}

// A face that does not carry a character in the document is refused, and the
// refusal names the character. Printing a blank in its place would be a report
// that silently lost a glyph.
func TestPDFWithAFontRefusesACharacterItDoesNotCarry(t *testing.T) {
	font := japaneseFont(t)
	document := recordDocument(t)
	document.Sections[0].Fields = append(document.Sections[0].Fields, reportmedia.Field{
		Label: "rare", Value: reportmedia.Value("𠮷"),
	})
	_, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font})
	if err == nil {
		t.Fatal("a character outside the face was drawn anyway")
	}
}

// The page break and the repeated header keep working with an embedded face: the
// face changes how text is measured, not where the declared break falls.
func TestPDFWithAFontKeepsTheDeclaredPageBreak(t *testing.T) {
	font := japaneseFont(t)
	document := headerDetailDocument(t)
	plain, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font})
	if err != nil {
		t.Fatal(err)
	}
	book, err := reportmedia.PDFWithOptions(document, reportmedia.PDFOptions{Font: font, Book: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(book) <= len(plain) {
		t.Fatal("the book layout did not add pages")
	}
	if !strings.Contains(string(book), "/Identity-H") {
		t.Fatal("the book layout lost the embedded face")
	}
}

// The workbook is unaffected by the face: a spreadsheet carries UTF-8 text
// without a font program, so the same document reaches XLSX with or without one.
func TestXLSXIsUnchangedByTheSuppliedFont(t *testing.T) {
	document := headerDetailDocument(t)
	first, err := reportmedia.XLSX(document)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xlsxSheet(t, first), "Header") {
		t.Fatal("the workbook does not carry the section heading")
	}
	// A view is not consulted for a font at all, so this is a structural check:
	// the adapter path has no font parameter to get wrong.
	if view, err := applicationview.BuildHeaderDetail(headerDetailWorld(), "order_entry", "order_entry.order_lines"); err != nil {
		t.Fatal(err)
	} else if reportmedia.FromHeaderDetail(view).Source.Pattern != document.Source.Pattern {
		t.Fatal("the document changed between two derivations of one view")
	}
}
