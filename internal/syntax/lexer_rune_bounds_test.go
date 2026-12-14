package syntax

import (
	"errors"
	"strings"
	"testing"
)

// TestUnknownCharacterErrorsCoverTheWholeCharacter fixes #4169's adopted lexer
// rule: a diagnostic's range for a disallowed character covers the UTF-8 rune,
// not one byte of it, and an EOF range is zero-length rather than one byte
// past the source.
func TestUnknownCharacterErrorsCoverTheWholeCharacter(t *testing.T) {
	lexerError := func(src string) *LexError {
		t.Helper()
		lexer := NewLexer(src)
		_, err := lexer.Next()
		var lex *LexError
		if !errors.As(err, &lex) {
			t.Fatalf("%q: error=%v, want a LexError", src, err)
		}
		return lex
	}
	for _, tc := range []struct {
		name       string
		src        string
		start, end int
		runeText   string
	}{
		{"ascii", "@", 0, 1, "@"},
		{"japanese", "数", 0, len("数"), "数"},
		{"astral", "𠮷", 0, len("𠮷"), "𠮷"},
		{"after crlf", "\r\n数", 2, 2 + len("数"), "数"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lex := lexerError(tc.src)
			if lex.Start.Offset != tc.start || lex.End.Offset != tc.end {
				t.Fatalf("range=[%d,%d), want [%d,%d)", lex.Start.Offset, lex.End.Offset, tc.start, tc.end)
			}
			if lex.Start.Column != 1 || lex.End.Column != 2 {
				t.Fatalf("columns=%d..%d, want 1..2", lex.Start.Column, lex.End.Column)
			}
			if !strings.Contains(lex.Msg, tc.runeText) {
				t.Fatalf("message=%q, want it to name %q", lex.Msg, tc.runeText)
			}
		})
	}

	// An invalid byte has no character: the range is one byte and the message
	// says byte, not a manufactured U+FFFD.
	lex := lexerError(string([]byte{0xff}))
	if lex.Start.Offset != 0 || lex.End.Offset != 1 {
		t.Fatalf("invalid byte range=[%d,%d), want [0,1)", lex.Start.Offset, lex.End.Offset)
	}
	if !strings.Contains(lex.Msg, "unexpected byte") {
		t.Fatalf("message=%q, want it to say byte", lex.Msg)
	}

	// EOF after "(" has a zero-length range at the end of the source.
	lexer := NewLexer("decimal(")
	if _, err := lexer.Next(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := lexer.TryConsumeDecimalWidth(); err == nil {
		t.Fatal("decimal( at EOF did not fail")
	} else {
		var lexErr *LexError
		if !errors.As(err, &lexErr) {
			t.Fatalf("error=%v, want a LexError", err)
		}
		if lexErr.Start.Offset != len("decimal(") || lexErr.End.Offset != len("decimal(") {
			t.Fatalf("EOF range=[%d,%d), want a zero-length range at %d", lexErr.Start.Offset, lexErr.End.Offset, len("decimal("))
		}
	}
}
