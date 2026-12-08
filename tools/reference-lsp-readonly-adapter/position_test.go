package main

import "testing"

// TestByteOffsetAtMultibyteAndEmoji checks the character offset is measured in
// bytes, not runes or UTF-16 code units, so a Japanese or emoji prefix shifts
// the offset by its byte length.
func TestByteOffsetAtMultibyteAndEmoji(t *testing.T) {
	// "あいう" is 9 bytes; emoji is 4 bytes.
	content := []byte("あいう\n😀x\n")
	cases := []struct {
		name      string
		line      int
		character int
		want      int
	}{
		{"start", 0, 0, 0},
		{"after first kanji", 0, 3, 3},
		{"after second kanji", 0, 6, 6},
		{"clamped to line end", 0, 99, 9},
		{"second line start", 1, 0, 10},
		{"after emoji", 1, 4, 14},
		{"at x", 1, 4 + 0, 14},
		{"after x", 1, 5, 15},
		{"clamped second line", 1, 99, 15},
	}
	for _, tc := range cases {
		got, ok := byteOffsetAt(content, tc.line, tc.character)
		if !ok {
			t.Fatalf("%s: byteOffsetAt reported out of range", tc.name)
		}
		if got != tc.want {
			t.Fatalf("%s: byteOffsetAt(%d,%d) = %d, want %d", tc.name, tc.line, tc.character, got, tc.want)
		}
	}
}

// TestByteOffsetAtCRLF checks a CRLF line ending: the CR belongs to the line,
// and the next line starts after the LF.
func TestByteOffsetAtCRLF(t *testing.T) {
	content := []byte("ab\r\ncd\r\n")
	cases := []struct{ line, char, want int }{
		{0, 0, 0},
		{0, 1, 1},
		{0, 2, 2}, // the CR byte
		{1, 0, 4}, // after "ab\r\n"
		{1, 2, 6},
	}
	for _, tc := range cases {
		got, ok := byteOffsetAt(content, tc.line, tc.char)
		if !ok || got != tc.want {
			t.Fatalf("CRLF byteOffsetAt(%d,%d) = %d,%v want %d", tc.line, tc.char, got, ok, tc.want)
		}
	}
}

// TestByteOffsetAtLF checks LF-only content.
func TestByteOffsetAtLF(t *testing.T) {
	content := []byte("ab\ncd\n")
	if got, ok := byteOffsetAt(content, 1, 0); !ok || got != 3 {
		t.Fatalf("LF line 1 start = %d,%v want 3", got, ok)
	}
	if got, ok := byteOffsetAt(content, 1, 2); !ok || got != 5 {
		t.Fatalf("LF line 1 char 2 = %d,%v want 5", got, ok)
	}
	if _, ok := byteOffsetAt(content, 5, 0); ok {
		t.Fatalf("out-of-range line was accepted")
	}
}

// TestRangeToLSPShiftsToOneBasedZeroBased checks the 1-based byte range becomes
// a 0-based LSP range by a pure subtraction.
func TestRangeToLSPShiftsToOneBasedZeroBased(t *testing.T) {
	got := rangeToLSP(sourceRange(7, 12, 7, 48))
	start := got["start"].(lspPosition)
	end := got["end"].(lspPosition)
	if start.Line != 6 || start.Character != 11 {
		t.Fatalf("start = %+v, want line 6 char 11", start)
	}
	if end.Line != 6 || end.Character != 47 {
		t.Fatalf("end = %+v, want line 6 char 47", end)
	}
}
