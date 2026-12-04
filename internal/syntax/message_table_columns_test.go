package syntax_test

import (
	"testing"

	"tei/internal/syntax"
)

// The column-kind constants are the vocabulary a message table's header is read
// against. A header that names the kind constant and a text column using the
// text constant must parse into those columns; a header that names neither is
// refused. Testing the constants through the parser is what shows the words are
// produced, not only declared.

// A table whose header uses the declared kind and text columns parses into
// exactly those columns.
func TestDeclaredColumnKindsAreTheAcceptedHeaderVocabulary(t *testing.T) {
	table := "| " + string(syntax.MessageColumnID) + " | " + string(syntax.MessageColumnKind) +
		" | " + string(syntax.MessageColumnText) + "@ja |\n| --- | --- | --- |\n" +
		"| sales.stock_short | rejected | {n} item(s) short |\n"
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages -->", table)
	if err != nil {
		t.Fatalf("a table using the declared column kinds was rejected: %v", err)
	}
	if len(parsed.Rows) != 1 {
		t.Fatalf("rows=%d, want 1", len(parsed.Rows))
	}
	if string(parsed.Rows[0].ID) != "sales.stock_short" || parsed.Rows[0].Kind != "rejected" {
		t.Fatalf("row=%+v, want the declared id and kind read", parsed.Rows[0])
	}
}

// A header that names a column the table does not declare is refused, so the
// accepted set really is the declared one and not "anything".
func TestAnUndeclaredColumnKindIsRefused(t *testing.T) {
	table := "| " + string(syntax.MessageColumnID) + " | not-a-kind |\n| --- | --- |\n" +
		"| sales.stock_short | rejected |\n"
	if _, err := parseMessages(t, "<!-- tei: messages sales.messages -->", table); err == nil {
		t.Fatal("a table with an undeclared column kind was accepted")
	}
}

// A text column with no language tag is refused: the text constant is a prefix,
// and the tag is what says which language the text is.
func TestATextColumnWithoutALanguageTagIsRefused(t *testing.T) {
	table := "| " + string(syntax.MessageColumnID) + " | " + string(syntax.MessageColumnText) + " |\n| --- | --- |\n" +
		"| sales.stock_short | {n} item(s) short |\n"
	if _, err := parseMessages(t, "<!-- tei: messages sales.messages -->", table); err == nil {
		t.Fatal("a text column without a language tag was accepted")
	}
}
