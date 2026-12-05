package reportmedia

// This file writes the PDF objects that embed a TrueType font.
//
// The font program is embedded as it was supplied, so a reader of the PDF gets
// exactly the bytes the caller chose. The mapping is Identity-H: a character is
// addressed by its own glyph index, which the font's cmap supplied, so no glyph
// name table and no encoding table are invented.
//
// A font is embedded in full. Subsetting would shrink the file, but it would also
// mean rewriting the font program, and a report that prints one glyph wrong
// because the subset was built incorrectly is worse than a larger file. The
// caller can still bound the file with the render budget.

import (
	"fmt"
	"strings"
)

// drawString encodes one run of text for a page. With a supplied font the text
// becomes Identity-H hex, one two-byte glyph index per character; without one it
// is a WinAnsi literal string, and a character the built-in faces cannot carry is
// refused.
func drawString(text string, font *embeddedFont) (string, error) {
	if font == nil {
		return pdfString(text)
	}
	encoded, err := font.Encode(text)
	if err != nil {
		return "", err
	}
	return hexOf(encoded), nil
}

// hexOf renders bytes as an uppercase hex PDF string.
func hexOf(raw []byte) string {
	const digits = "0123456789ABCDEF"
	out := make([]byte, 0, len(raw)*2)
	for _, b := range raw {
		out = append(out, digits[b>>4], digits[b&0x0f])
	}
	return string(out)
}

// fontObjects returns the objects that make up an embedded font, as bodies for
// the PDF object table. It returns them in dependency order so the caller can add
// them one after another and use the first id as the font resource.
//
// The objects are:
//  1. the font file stream (/FontFile2),
//  2. the font descriptor,
//  3. the CIDFont,
//  4. the Type0 font that the page resources name.
func fontObjects(font *embeddedFont) []string {
	name := font.Name
	if name == "" {
		name = "TEIEmbeddedFont"
	}
	name = sanitizeFontName(name)

	bbox := fmt.Sprintf("[%d %d %d %d]", font.BBox[0], font.BBox[1], font.BBox[2], font.BBox[3])
	italicAngle := 0
	flags := 32 // nonsymbolic
	if font.Italic {
		flags |= 64
		italicAngle = -12
	}
	if font.Bold {
		flags |= 1 << 18 // ForceBold
	}
	capHeight := font.CapHeight
	if capHeight == 0 {
		capHeight = font.Ascent
	}
	// StemV has no exact value in the font; 80 is the usual value for a regular
	// TrueType face and only affects synthetic bolding by a viewer that has the
	// real face anyway.
	stemV := 80

	// The descriptor needs the file first, and the CIDFont needs the descriptor,
	// so the file and descriptor are written before the CIDFont body is built.
	fontFile := fmt.Sprintf("<< /Length %d /Length1 %d >>\nstream\n%s\nendstream",
		len(font.Program), len(font.Program), string(font.Program))

	descriptor := fmt.Sprintf(
		"<< /Type /FontDescriptor /FontName /%s /Flags %d /FontBBox %s /ItalicAngle %d "+
			"/Ascent %d /Descent %d /CapHeight %d /StemV %d /FontFile2 1 0 R >>",
		name, flags, bbox, italicAngle, font.Ascent, font.Descent, capHeight, stemV)

	// /W lists an advance for every glyph the document can draw. Listing all of
	// them keeps the file self-describing and lets a viewer select and copy text
	// at the same widths the document was laid out with.
	widths := fontWidthArray(font)

	cidFont := fmt.Sprintf(
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s "+
			"/CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> "+
			"/FontDescriptor 2 0 R /CIDToGIDMap /Identity /W %s >>",
		name, widths)

	type0 := fmt.Sprintf(
		"<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [3 0 R] >>",
		name)

	return []string{fontFile, descriptor, cidFont, type0}
}

// fontWidthArray renders /W. Each glyph gets its own entry, which is longer than
// a run-length form but cannot be misread: a wrong range silently mis-spaces
// every glyph after it.
func fontWidthArray(font *embeddedFont) string {
	glyphs := make([]uint16, 0, len(font.Widths))
	for glyph := range font.Widths {
		glyphs = append(glyphs, glyph)
	}
	sortGlyphs(glyphs)
	var out strings.Builder
	out.WriteByte('[')
	for _, glyph := range glyphs {
		width := font.Widths[glyph]
		fmt.Fprintf(&out, "%d [%d] ", glyph, width)
	}
	out.WriteByte(']')
	return out.String()
}

// sortGlyphs orders glyph indices ascending with a small insertion sort; the
// arrays here are a few thousand entries at most and this avoids pulling a sort
// of uint16 into the file's import list.
func sortGlyphs(values []uint16) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// sanitizeFontName keeps only the characters a PDF name may hold, so a font whose
// internal name carries a space or a slash does not break the file.
func sanitizeFontName(name string) string {
	var out strings.Builder
	for _, r := range name {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "TEIEmbeddedFont"
	}
	return out.String()
}
