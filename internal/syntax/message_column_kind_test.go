package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

// TestMessageColumnKindsNameTheHeaderWords fixes the column vocabulary. The kind
// and text column words are how a header cell is recognised, so each one must be
// shown to route a real header rather than merely being declared.
func TestMessageColumnKindsNameTheHeaderWords(t *testing.T) {
	// A kind column routes to MessageColumnKind, and each text@<lang> column to
	// MessageColumnText, whatever the languages are.
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | kind | text@ja | text@en |\n| --- | --- | --- | --- |\n"+
			"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err != nil {
		t.Fatalf("the header was rejected: %v", err)
	}
	if len(parsed.Languages) != 2 {
		t.Fatalf("text columns=%d, want the two languages", len(parsed.Languages))
	}
	// The identity and the kind stay design definitions, and both are read from
	// the columns whose headings are the declared words.
	if string(parsed.Rows[0].ID) != "sales.stock_short" {
		t.Fatalf("id=%q", parsed.Rows[0].ID)
	}
	if parsed.Rows[0].Kind != "rejected" {
		t.Fatalf("kind=%q; the kind column was not read", parsed.Rows[0].Kind)
	}
	// A header without the kind word is refused: the kind is not optional.
	if _, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | text@ja | text@en |\n| --- | --- | --- |\n| sales.stock_short | a | b |\n"); err == nil {
		t.Fatalf("a table without the kind column was accepted")
	}
	// A header without any text word is refused as well.
	if _, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | kind |\n| --- | --- |\n| sales.stock_short | rejected |\n"); err == nil {
		t.Fatalf("a table without a text column was accepted")
	}

	// The constants name exactly the words the parser recognises.
	if string(syntax.MessageColumnKind) != "kind" {
		t.Fatalf("MessageColumnKind=%q", syntax.MessageColumnKind)
	}
	if string(syntax.MessageColumnText) != "text" {
		t.Fatalf("MessageColumnText=%q", syntax.MessageColumnText)
	}
}
