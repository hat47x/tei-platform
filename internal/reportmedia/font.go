package reportmedia

// This file reads the parts of a TrueType font that the PDF writer needs to
// embed it: the glyph index of a character, the advance width of a glyph, and
// the few descriptor numbers a viewer uses to lay the font out.
//
// It reads a font the caller supplies. TEI does not bundle a font and does not
// pick one from the operating system: a font is a licensed asset whose terms
// differ per file, so the choice and its licence belong to the caller. What this
// file guarantees is narrower and checkable: the bytes handed in are the bytes
// embedded, and the glyphs drawn are the ones the font itself maps.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// ErrUnsupportedFont reports a font this writer cannot embed. It is returned
// instead of substituting a different face, because a report printed in a face
// nobody chose is not the report that was asked for.
var ErrUnsupportedFont = errors.New("report media cannot embed this font")

// maxEmbeddedFontBytes bounds the font this writer will read. A report renderer
// reads a font from the caller's filesystem; an unbounded read would let a
// mis-specified path exhaust memory before any page is laid out.
const maxEmbeddedFontBytes = 64 << 20

// embeddedFont is one TrueType font prepared for embedding.
//
// Glyph indices are the font's own; the PDF side uses Identity-H, so a character
// is addressed by its glyph index and no glyph-name table is needed.
type embeddedFont struct {
	// Name is the PostScript name written into the font dictionaries. It comes
	// from the font's name table when it is available, so a reader of the PDF can
	// tell which face was embedded.
	Name string
	// UnitsPerEm scales the font's design units to PDF text space.
	UnitsPerEm float64
	// Ascent, Descent and CapHeight are in design units, as the font states.
	Ascent, Descent, CapHeight int
	// BBox is the font's declared bounding box in design units.
	BBox [4]int
	// Bold and Italic are the font's declared style flags.
	Bold, Italic bool
	// Glyphs maps a rune to the font's glyph index.
	Glyphs map[rune]uint16
	// Widths maps a glyph index to its advance width in design units.
	Widths map[uint16]uint16
	// Bytes is the font program to embed, exactly as the caller supplied it.
	Bytes []byte
	// Program is the embedded form. For a TrueType outline font this is the
	// font file itself.
	Program []byte
}

// trueTypeFont parses the tables this writer needs. Anything it does not
// understand is refused rather than approximated: a font whose cmap format is
// not one of the three handled below may map a character the writer would then
// miss, and a missing glyph prints as nothing.
func trueTypeFont(raw []byte) (*embeddedFont, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: no font bytes", ErrUnsupportedFont)
	}
	if len(raw) < 4 {
		return nil, fmt.Errorf("%w: the font header is short", ErrUnsupportedFont)
	}
	if len(raw) > maxEmbeddedFontBytes {
		return nil, fmt.Errorf("%w: %d bytes exceeds the %d byte limit",
			ErrUnsupportedFont, len(raw), maxEmbeddedFontBytes)
	}
	if string(raw[:4]) != "\x00\x01\x00\x00" && string(raw[:4]) != "true" {
		// A TrueType Collection ("ttcf") holds several fonts; this writer does
		// not choose one for the caller.
		if string(raw[:4]) == "ttcf" {
			return nil, fmt.Errorf("%w: a font collection holds several faces; pass a single .ttf", ErrUnsupportedFont)
		}
		return nil, fmt.Errorf("%w: not a TrueType outline font", ErrUnsupportedFont)
	}
	table, err := trueTypeTables(raw)
	if err != nil {
		return nil, err
	}
	for _, required := range []string{"head", "hhea", "hmtx", "cmap", "loca", "maxp", "glyf"} {
		if _, ok := table[required]; !ok {
			return nil, fmt.Errorf("%w: the font has no %s table", ErrUnsupportedFont, required)
		}
	}

	font := &embeddedFont{Bytes: raw, Program: raw, Glyphs: map[rune]uint16{}, Widths: map[uint16]uint16{}}
	head := tableBytes(raw, table["head"])
	if len(head) < 54 {
		return nil, fmt.Errorf("%w: the head table is short", ErrUnsupportedFont)
	}
	font.UnitsPerEm = float64(binary.BigEndian.Uint16(head[18:20]))
	if font.UnitsPerEm <= 0 {
		return nil, fmt.Errorf("%w: unitsPerEm is zero", ErrUnsupportedFont)
	}
	font.BBox = [4]int{
		int(int16(binary.BigEndian.Uint16(head[36:38]))),
		int(int16(binary.BigEndian.Uint16(head[38:40]))),
		int(int16(binary.BigEndian.Uint16(head[40:42]))),
		int(int16(binary.BigEndian.Uint16(head[42:44]))),
	}

	hhea := tableBytes(raw, table["hhea"])
	if len(hhea) < 36 {
		return nil, fmt.Errorf("%w: the hhea table is short", ErrUnsupportedFont)
	}
	font.Ascent = int(int16(binary.BigEndian.Uint16(hhea[4:6])))
	font.Descent = int(int16(binary.BigEndian.Uint16(hhea[6:8])))
	numberOfHMetrics := int(binary.BigEndian.Uint16(hhea[34:36]))

	maxp := tableBytes(raw, table["maxp"])
	if len(maxp) < 6 {
		return nil, fmt.Errorf("%w: the maxp table is short", ErrUnsupportedFont)
	}
	numGlyphs := int(binary.BigEndian.Uint16(maxp[4:6]))

	if err := font.readWidths(tableBytes(raw, table["hmtx"]), numberOfHMetrics, numGlyphs); err != nil {
		return nil, err
	}
	if err := font.readCmap(tableBytes(raw, table["cmap"])); err != nil {
		return nil, err
	}
	font.Name = trueTypeName(tableBytes(raw, table["name"]))
	if font.Bold, font.Italic = trueTypeStyle(tableBytes(raw, table["OS/2"]), head); font.Bold || font.Italic {
		// Style flags are descriptive only; they do not change the glyphs.
		_ = font.Bold
	}
	return font, nil
}

// readWidths fills the advance width of every glyph. In a TrueType font the
// first numberOfHMetrics entries are stored as pairs and the rest share the last
// advance, so a font with a narrow tail does not repeat the same value once per
// glyph.
func (f *embeddedFont) readWidths(hmtx []byte, numberOfHMetrics, numGlyphs int) error {
	if numberOfHMetrics <= 0 || numberOfHMetrics > numGlyphs {
		return fmt.Errorf("%w: numberOfHMetrics %d for %d glyphs", ErrUnsupportedFont, numberOfHMetrics, numGlyphs)
	}
	if need := numberOfHMetrics * 4; len(hmtx) < need {
		return fmt.Errorf("%w: the hmtx table is short", ErrUnsupportedFont)
	}
	var last uint16
	for i := 0; i < numberOfHMetrics; i++ {
		last = binary.BigEndian.Uint16(hmtx[i*4 : i*4+2])
		f.Widths[uint16(i)] = last
	}
	for i := numberOfHMetrics; i < numGlyphs; i++ {
		f.Widths[uint16(i)] = last
	}
	return nil
}

// readCmap maps runes to glyph indices. Formats 4, 12 and 6 are handled: they
// cover the BMP and the supplementary planes a report's text is drawn from. A
// font whose only usable table is another format is refused, because guessing
// would silently drop characters.
func (f *embeddedFont) readCmap(cmap []byte) error {
	if len(cmap) < 4 {
		return fmt.Errorf("%w: the cmap table is short", ErrUnsupportedFont)
	}
	count := int(binary.BigEndian.Uint16(cmap[2:4]))
	type candidate struct {
		offset int
		format uint16
		score  int
	}
	var candidates []candidate
	for i := 0; i < count; i++ {
		base := 4 + i*8
		if base+8 > len(cmap) {
			break
		}
		platform := binary.BigEndian.Uint16(cmap[base : base+2])
		encoding := binary.BigEndian.Uint16(cmap[base+2 : base+4])
		offset := int(binary.BigEndian.Uint32(cmap[base+4 : base+8]))
		if offset+2 > len(cmap) {
			continue
		}
		format := binary.BigEndian.Uint16(cmap[offset : offset+2])
		score := 0
		switch {
		case platform == 3 && (encoding == 10 || encoding == 1):
			score = 3 // Windows Unicode
		case platform == 0:
			score = 2 // Unicode
		case platform == 3 && encoding == 0:
			score = 1 // Windows symbol
		default:
			continue
		}
		switch format {
		case 4, 12, 6:
		default:
			continue
		}
		candidates = append(candidates, candidate{offset: offset, format: format, score: score})
	}
	if len(candidates) == 0 {
		return fmt.Errorf("%w: the cmap table has no Unicode mapping this writer reads", ErrUnsupportedFont)
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	var lastErr error
	for _, chosen := range candidates {
		var err error
		switch chosen.format {
		case 4:
			err = f.readCmap4(cmap[chosen.offset:])
		case 12:
			err = f.readCmap12(cmap[chosen.offset:])
		case 6:
			err = f.readCmap6(cmap[chosen.offset:])
		}
		if err == nil && len(f.Glyphs) > 0 {
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no characters were mapped")
	}
	return fmt.Errorf("%w: %v", ErrUnsupportedFont, lastErr)
}

func (f *embeddedFont) readCmap4(table []byte) error {
	if len(table) < 14 {
		return fmt.Errorf("cmap format 4 is short")
	}
	segCountX2 := int(binary.BigEndian.Uint16(table[6:8]))
	segCount := segCountX2 / 2
	if segCount == 0 {
		return fmt.Errorf("cmap format 4 declares no segments")
	}
	endBase := 14
	startBase := endBase + segCountX2 + 2
	deltaBase := startBase + segCountX2
	rangeBase := deltaBase + segCountX2
	if rangeBase+segCountX2 > len(table) {
		return fmt.Errorf("cmap format 4 is short")
	}
	for i := 0; i < segCount; i++ {
		end := int(binary.BigEndian.Uint16(table[endBase+i*2 : endBase+i*2+2]))
		start := int(binary.BigEndian.Uint16(table[startBase+i*2 : startBase+i*2+2]))
		delta := int16(binary.BigEndian.Uint16(table[deltaBase+i*2 : deltaBase+i*2+2]))
		rangeOffsetAt := rangeBase + i*2
		rangeOffset := int(binary.BigEndian.Uint16(table[rangeOffsetAt : rangeOffsetAt+2]))
		if start == 0xffff {
			continue
		}
		for code := start; code <= end && code <= 0xffff; code++ {
			var glyph uint16
			if rangeOffset == 0 {
				glyph = uint16(code + int(delta))
			} else {
				// The offset is from this segment's rangeOffset slot.
				at := rangeOffsetAt + rangeOffset + (code-start)*2
				if at+2 > len(table) {
					continue
				}
				raw := binary.BigEndian.Uint16(table[at : at+2])
				if raw == 0 {
					continue
				}
				glyph = uint16(int(raw) + int(delta))
			}
			if glyph != 0 {
				f.Glyphs[rune(code)] = glyph
			}
		}
	}
	return nil
}

func (f *embeddedFont) readCmap12(table []byte) error {
	if len(table) < 16 {
		return fmt.Errorf("cmap format 12 is short")
	}
	groups := int(binary.BigEndian.Uint32(table[12:16]))
	for i := 0; i < groups; i++ {
		at := 16 + i*12
		if at+12 > len(table) {
			return fmt.Errorf("cmap format 12 is short")
		}
		start := binary.BigEndian.Uint32(table[at : at+4])
		end := binary.BigEndian.Uint32(table[at+4 : at+8])
		startGlyph := binary.BigEndian.Uint32(table[at+8 : at+12])
		if end < start || end-start > 0x10000 {
			continue
		}
		for code := start; code <= end; code++ {
			glyph := startGlyph + (code - start)
			if glyph == 0 || glyph > 0xffff {
				continue
			}
			f.Glyphs[rune(code)] = uint16(glyph)
		}
	}
	return nil
}

func (f *embeddedFont) readCmap6(table []byte) error {
	if len(table) < 10 {
		return fmt.Errorf("cmap format 6 is short")
	}
	first := int(binary.BigEndian.Uint16(table[6:8]))
	count := int(binary.BigEndian.Uint16(table[8:10]))
	for i := 0; i < count; i++ {
		at := 10 + i*2
		if at+2 > len(table) {
			return fmt.Errorf("cmap format 6 is short")
		}
		glyph := binary.BigEndian.Uint16(table[at : at+2])
		if glyph == 0 {
			continue
		}
		f.Glyphs[rune(first+i)] = glyph
	}
	return nil
}

// Width returns the advance width of a glyph in text space, where the font size
// is 1. A glyph the font does not list is given the font's average width only so
// the layout does not collapse; the glyph itself still prints as a missing
// character, which the caller is expected to prevent by checking CanDraw.
func (f *embeddedFont) Width(glyph uint16) float64 {
	width, ok := f.Widths[glyph]
	if !ok {
		return 500 / 1000
	}
	return float64(width) / f.UnitsPerEm
}

// Measure returns the width of text in text space at one point of font size,
// counted in the glyphs the font maps. A character the font does not map is
// counted as missing and contributes the fallback width.
func (f *embeddedFont) Measure(text string) float64 {
	total := 0.0
	for _, r := range text {
		glyph, ok := f.Glyphs[r]
		if !ok {
			total += 500 / 1000
			continue
		}
		total += f.Width(glyph)
	}
	return total
}

// CanDraw reports the first character of text the font does not map, so a caller
// can refuse the render instead of printing a blank. It returns 0, true when
// every character is mapped.
func (f *embeddedFont) CanDraw(text string) (rune, bool) {
	for _, r := range text {
		if _, ok := f.Glyphs[r]; !ok {
			return r, false
		}
	}
	return 0, true
}

// Encode returns the Identity-H text for text: one two-byte glyph index per
// character, in the order the font maps them.
func (f *embeddedFont) Encode(text string) ([]byte, error) {
	encoded := make([]byte, 0, len(text)*2)
	for _, r := range text {
		glyph, ok := f.Glyphs[r]
		if !ok {
			return nil, fmt.Errorf("%w: the font does not map %q (U+%04X)", ErrUnsupportedFont, r, r)
		}
		encoded = append(encoded, byte(glyph>>8), byte(glyph))
	}
	return encoded, nil
}

func trueTypeTables(raw []byte) (map[string][2]int, error) {
	if len(raw) < 12 {
		return nil, fmt.Errorf("%w: the font header is short", ErrUnsupportedFont)
	}
	count := int(binary.BigEndian.Uint16(raw[4:6]))
	tables := make(map[string][2]int, count)
	for i := 0; i < count; i++ {
		at := 12 + i*16
		if at+16 > len(raw) {
			return nil, fmt.Errorf("%w: the table directory is short", ErrUnsupportedFont)
		}
		name := string(raw[at : at+4])
		offset := int(binary.BigEndian.Uint32(raw[at+8 : at+12]))
		length := int(binary.BigEndian.Uint32(raw[at+12 : at+16]))
		if offset < 0 || length < 0 || offset+length > len(raw) {
			return nil, fmt.Errorf("%w: the %s table is outside the file", ErrUnsupportedFont, name)
		}
		tables[name] = [2]int{offset, length}
	}
	return tables, nil
}

func tableBytes(raw []byte, span [2]int) []byte {
	if span[1] == 0 || span[0] >= len(raw) {
		return nil
	}
	end := span[0] + span[1]
	if end > len(raw) {
		end = len(raw)
	}
	return raw[span[0]:end]
}

// trueTypeName reads the PostScript name from the name table. It is used to label
// the embedded font; an unreadable name leaves the field empty rather than making
// the whole font unusable.
func trueTypeName(name []byte) string {
	if len(name) < 6 {
		return ""
	}
	count := int(binary.BigEndian.Uint16(name[2:4]))
	stringOffset := int(binary.BigEndian.Uint16(name[4:6]))
	for i := 0; i < count; i++ {
		at := 6 + i*12
		if at+12 > len(name) {
			break
		}
		platform := binary.BigEndian.Uint16(name[at : at+2])
		nameID := binary.BigEndian.Uint16(name[at+6 : at+8])
		length := int(binary.BigEndian.Uint16(name[at+8 : at+10]))
		offset := int(binary.BigEndian.Uint16(name[at+10 : at+12]))
		if nameID != 6 {
			continue
		}
		start := stringOffset + offset
		if start+length > len(name) {
			continue
		}
		value := name[start : start+length]
		if platform == 3 || platform == 0 {
			// UTF-16BE
			decoded := make([]rune, 0, length/2)
			for j := 0; j+1 < length; j += 2 {
				decoded = append(decoded, rune(binary.BigEndian.Uint16(value[j:j+2])))
			}
			return string(decoded)
		}
		return string(value)
	}
	return ""
}

// trueTypeStyle reads the bold and italic flags. They only affect the PDF
// descriptor, never the glyphs.
func trueTypeStyle(os2, head []byte) (bold, italic bool) {
	if len(os2) >= 6 {
		selection := binary.BigEndian.Uint16(os2[62:64])
		_ = selection
	}
	if len(head) >= 46 {
		macStyle := binary.BigEndian.Uint16(head[44:46])
		bold = macStyle&1 != 0
		italic = macStyle&2 != 0
	}
	return bold, italic
}
