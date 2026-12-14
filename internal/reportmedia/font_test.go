package reportmedia

import (
	"errors"
	"os"
	"testing"
)

// These tests read a font the machine supplies. They skip when no font is
// available, because the repository does not bundle one: a font is a licensed
// asset and TEI does not ship it. The skip is not a claim that embedding works;
// the pass is.

// japaneseFontPath returns a TrueType font with Japanese coverage, or "".
func japaneseFontPath() string {
	for _, path := range []string{
		`C:\Windows\Fonts\yumin.ttf`,
		`C:\Windows\Fonts\msgothic.ttc`,
		`/usr/share/fonts/truetype/fonts-japanese-gothic.ttf`,
		`/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc`,
	} {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			return path
		}
	}
	return ""
}

func TestTrueTypeFontReadsARealJapaneseFont(t *testing.T) {
	path := japaneseFontPath()
	if path == "" {
		t.Skip("no TrueType font on this machine; embedding was not exercised")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	font, err := trueTypeFont(raw)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if font.UnitsPerEm <= 0 {
		t.Fatalf("unitsPerEm = %v", font.UnitsPerEm)
	}
	if len(font.Glyphs) == 0 {
		t.Fatal("the font mapped no characters")
	}
	// The characters below are the ones a TEI report actually prints: Japanese
	// labels from the reference Workspace and the two marker characters.
	for _, text := range []string{"顧客", "受注番号", "状態", "金額", "数量", "—", "(null)"} {
		if r, ok := font.CanDraw(text); !ok {
			// A font need not carry the em dash or ASCII; report which.
			if text == "—" || text == "(null)" {
				t.Logf("%s does not map %q (U+%04X); the fallback face covers it", path, r, r)
				continue
			}
			t.Fatalf("%s does not map %q (U+%04X)", path, r, r)
		}
	}
	// A width must be positive and scaled to the design units.
	glyph := font.Glyphs['顧']
	if width := font.Width(glyph); width <= 0 || width > 4 {
		t.Fatalf("width of 顧 = %v, want a positive width in text space", width)
	}
	// Encode produces two bytes per character and decodes back to the glyphs.
	encoded, err := font.Encode("顧客")
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 4 {
		t.Fatalf("encoded %q to %d bytes, want 4", "顧客", len(encoded))
	}
}

// A font collection holds several faces, and this writer will not pick one for
// the caller. It refuses instead of embedding an arbitrary face.
func TestTrueTypeFontRefusesACollection(t *testing.T) {
	path := `C:\Windows\Fonts\msgothic.ttc`
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skip("no font collection on this machine")
	}
	if _, err := trueTypeFont(raw); err == nil {
		t.Fatal("a font collection was accepted")
	}
}

// A byte slice that is not a font is refused rather than parsed as garbage.
func TestTrueTypeFontRefusesNonFontBytes(t *testing.T) {
	if _, err := trueTypeFont([]byte("not a font at all")); err == nil {
		t.Fatal("non-font bytes were accepted")
	}
	if _, err := trueTypeFont(nil); err == nil {
		t.Fatal("an empty font was accepted")
	}
}

// A truncated signature must be refused before inspecting its first four bytes.
// Use slices with exactly the supplied capacity to exercise the bounds check.
func TestTrueTypeFontRefusesTruncatedSignature(t *testing.T) {
	for n := 1; n < 4; n++ {
		raw := make([]byte, n)
		copy(raw, "\x00\x01\x00\x00")
		if font, err := trueTypeFont(raw); font != nil || !errors.Is(err, ErrUnsupportedFont) {
			t.Errorf("%d bytes: font=%v err=%v, want ErrUnsupportedFont", n, font, err)
		}
	}
}

// The refusal for an unusable font is its own error, so a caller can tell "name
// another file" from "this face does not carry the character". A caller that
// received one error where the other was meant would repair the wrong thing.
func TestTrueTypeFontRefusalIsItsOwnError(t *testing.T) {
	if _, err := trueTypeFont([]byte("not a font")); !errors.Is(err, ErrUnsupportedFont) {
		t.Fatalf("err = %v, want ErrUnsupportedFont", err)
	}
	if ErrUnsupportedFont == nil || ErrUnsupportedCharacter == nil {
		t.Fatal("a refusal error is nil")
	}
	if errors.Is(ErrUnsupportedFont, ErrUnsupportedCharacter) ||
		errors.Is(ErrUnsupportedCharacter, ErrUnsupportedFont) {
		t.Fatal("the font refusal and the character refusal are not distinct")
	}
}
