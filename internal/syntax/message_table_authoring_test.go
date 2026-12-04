package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/syntax"
)

const messageHeader = "| id | kind | text@ja | text@en |\n| --- | --- | --- | --- |\n"

// japaneseShort and englishShort are the two languages of one message. They
// state the same placeholder, which is what the design contract requires.
const (
	japaneseShort = "在庫が{shortage}個足りません"
	englishShort  = "{shortage} item(s) short in stock"
)

func parseMessages(t *testing.T, mark, table string) (syntax.MessageTableAuthoring, error) {
	t.Helper()
	document, err := syntax.ScanTEIMarkdownDocument(mark + "\n" + table + "\n")
	if err != nil {
		t.Fatalf("the document was not scanned: %v", err)
	}
	if len(document.Tables) != 1 {
		t.Fatalf("tables=%d, want the one marked table", len(document.Tables))
	}
	return syntax.ParseMessageTable(document.Tables[0])
}

// A table with no editable column delegates nothing: every text changes with
// the application.
func TestMessageTableWithoutEditableKeepsEveryTextAsDesign(t *testing.T) {
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err != nil {
		t.Fatalf("a design-owned message table was rejected: %v", err)
	}
	if parsed.Delegated {
		t.Fatal("the table reports a delegated column")
	}
	if parsed.Refresh != "" {
		t.Fatalf("refresh=%q, want none", parsed.Refresh)
	}
	if len(parsed.Languages) != 2 {
		t.Fatalf("languages=%d, want 2", len(parsed.Languages))
	}
	for _, language := range parsed.Languages {
		if language.Editable {
			t.Errorf("column %q reports editable", language.Header)
		}
	}
	if len(parsed.Rows) != 1 {
		t.Fatalf("rows=%d, want 1", len(parsed.Rows))
	}
	row := parsed.Rows[0]
	if string(row.ID) != "sales.stock_short" || row.Kind != "rejected" {
		t.Fatalf("row=%+v", row)
	}
	if row.Texts["ja"] != japaneseShort || row.Texts["en"] != englishShort {
		t.Fatalf("texts=%+v", row.Texts)
	}
}

// A delegated column keeps the identity and the kind as design definitions and
// delegates only the text.
func TestMessageTableDelegatesOnlyTheNamedTextColumn(t *testing.T) {
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ja refresh=1m -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err != nil {
		t.Fatalf("a delegated message table was rejected: %v", err)
	}
	if !parsed.Delegated {
		t.Fatal("the table does not report a delegated column")
	}
	if parsed.Refresh != "1m" {
		t.Fatalf("refresh=%q, want 1m", parsed.Refresh)
	}
	if len(parsed.Editable) != 1 || parsed.Editable[0].Language != "ja" {
		t.Fatalf("editable=%+v", parsed.Editable)
	}
	editable := map[string]bool{}
	for _, language := range parsed.Languages {
		editable[language.Language] = language.Editable
	}
	if !editable["ja"] {
		t.Error("text@ja is not editable")
	}
	if editable["en"] {
		t.Error("text@en is editable, but the mark delegated only text@ja")
	}
}

// The identity and the kind are what the code and the display contract refer
// to, so they cannot be delegated. Neither can a bare `text` or a column that
// is not a text column at all.
func TestMessageTableRefusesDelegatingNonTextColumns(t *testing.T) {
	for _, column := range []string{"id", "kind", "text", "frobnicate"} {
		_, err := parseMessages(t, "<!-- tei: messages sales.messages editable="+column+" refresh=1m -->",
			messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
		if err == nil {
			t.Fatalf("editable=%q was accepted", column)
		}
		if !strings.Contains(err.Error(), "only a language text column") {
			t.Fatalf("editable=%q: error=%q, want it to say only a text column can be delegated", column, err)
		}
	}
	// `text@` names the column form but no language: that is a different
	// mistake and gets a different message.
	_, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ refresh=1m -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err == nil {
		t.Fatal("editable=text@ was accepted")
	}
	if !strings.Contains(err.Error(), "names no language") {
		t.Fatalf("error=%q, want it to say no language was named", err)
	}
}

// A delegated table must state when a change is read.
func TestMessageTableDelegationRequiresRefresh(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ja -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err == nil {
		t.Fatal("a delegated table with no refresh was accepted")
	}
	if !strings.Contains(err.Error(), "must state refresh=") {
		t.Fatalf("error=%q, want it to say refresh= is required", err)
	}
}

// A table that delegates nothing cannot state a refresh: nothing outside the
// application can change its texts.
func TestMessageTableDesignOnlyRefusesRefresh(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages refresh=1m -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err == nil {
		t.Fatal("a design-owned table with refresh= was accepted")
	}
	if !strings.Contains(err.Error(), "delegates no column") {
		t.Fatalf("error=%q", err)
	}
}

// A delegated language that is not a column delegates nothing while reading as
// if it had.
func TestMessageTableRefusesDelegatingAMissingColumn(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ko refresh=1m -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | "+englishShort+" |\n")
	if err == nil {
		t.Fatal("delegating a column the table does not have was accepted")
	}
	if !strings.Contains(err.Error(), "has no text@ko column") {
		t.Fatalf("error=%q", err)
	}
}

// A placeholder the design states but a translation drops makes the value it
// carried unreportable. The names are one design contract, so every language of
// a message must agree on them.
func TestMessageTableRefusesDroppedPlaceholder(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@en refresh=1m -->",
		messageHeader+"| sales.stock_short | rejected | "+japaneseShort+" | out of stock |\n")
	if err == nil {
		t.Fatal("a language that drops a placeholder was accepted")
	}
	if !strings.Contains(err.Error(), "different placeholders") {
		t.Fatalf("error=%q", err)
	}
	if !strings.Contains(err.Error(), "missing: {shortage}") {
		t.Fatalf("error=%q, want it to name the dropped placeholder", err)
	}
}

// A placeholder the design does not state is refused too: the row would render
// a name nobody supplies.
func TestMessageTableRefusesAnAddedPlaceholder(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+"| sales.stock_short | rejected | 在庫が足りません | "+englishShort+" |\n")
	if err == nil {
		t.Fatal("a language that adds a placeholder was accepted")
	}
	if !strings.Contains(err.Error(), "extra: {shortage}") {
		t.Fatalf("error=%q, want it to name the added placeholder", err)
	}
}

// A malformed placeholder is refused where it is written.
func TestMessageTableRefusesMalformedPlaceholder(t *testing.T) {
	for _, text := range []string{
		"short by {shortage",      // unclosed
		"short by shortage}",      // unbalanced close
		"short by {} items",       // empty name
		"short by {2short} items", // a name cannot start with a digit
	} {
		_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
			messageHeader+"| sales.stock_short | rejected | "+text+" | "+text+" |\n")
		if err == nil {
			t.Fatalf("text %q was accepted", text)
		}
	}
}

// A row that states no text for a language is not an empty text: the fallback
// contract decides about the missing language, and an empty message would
// render as nothing.
func TestMessageTableKeepsAMissingLanguageApartFromAnEmptyText(t *testing.T) {
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | kind | text@ja | text@en |\n| --- | --- | --- | --- |\n"+
			"| sales.stock_short | rejected | "+japaneseShort+" | |\n")
	if err != nil {
		t.Fatalf("a row with one language was rejected: %v", err)
	}
	if _, present := parsed.Rows[0].Texts["en"]; present {
		t.Fatal("an empty text cell was read as a stated English text")
	}
	if parsed.Rows[0].Texts["ja"] == "" {
		t.Fatal("the Japanese text was lost")
	}
}

// The placeholder names are compared per message, not across messages: two
// different messages carry different values.
func TestMessageTableComparesPlaceholdersPerMessage(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+
			"| sales.a | rejected | A{count} | A{count} |\n"+
			"| sales.b | conflict | B{other} | B{other} |\n")
	if err != nil {
		t.Fatalf("two messages with their own placeholders were rejected: %v", err)
	}
}

// A message table needs an id column, a kind column and at least one text
// column.
func TestMessageTableRequiresCoreColumns(t *testing.T) {
	cases := []struct{ name, table, message string }{
		{"id", "| kind | text@ja |\n| --- | --- |\n| rejected | x |\n", `needs the column "id"`},
		{"kind", "| id | text@ja |\n| --- | --- |\n| sales.a | x |\n", `needs the column "kind"`},
		{"text", "| id | kind |\n| --- | --- |\n| sales.a | rejected |\n", "at least one text@"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseMessages(t, "<!-- tei: messages sales.messages -->", tc.table)
			if err == nil {
				t.Fatalf("a table without %s was accepted", tc.name)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want it to say %q", err, tc.message)
			}
		})
	}
}

// An unknown column is refused instead of being read as a text column.
func TestMessageTableRefusesUnknownColumn(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | kind | text@ja | frobnicate |\n| --- | --- | --- | --- |\n| sales.a | rejected | x | y |\n")
	if err == nil {
		t.Fatal("an unknown column was accepted")
	}
	if !strings.Contains(err.Error(), "unknown column") {
		t.Fatalf("error=%q", err)
	}
}

// A message written twice is one identity with two declarations.
func TestMessageTableRefusesDuplicateMessage(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+
			"| sales.a | rejected | x | x |\n"+
			"| sales.a | conflict | y | y |\n")
	if err == nil {
		t.Fatal("a duplicated message was accepted")
	}
	if !strings.Contains(err.Error(), "written more than once") {
		t.Fatalf("error=%q", err)
	}
}

// The kind is required: an empty cell is not a default kind.
func TestMessageTableRequiresAKind(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+"| sales.a | | x | x |\n")
	if err == nil {
		t.Fatal("a message with no kind was accepted")
	}
	if !strings.Contains(err.Error(), "has no kind") {
		t.Fatalf("error=%q", err)
	}
}

// The table name is a canonical id.
func TestMessageTableRequiresQualifiedName(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages messages -->",
		messageHeader+"| sales.a | rejected | x | x |\n")
	if err == nil {
		t.Fatal("an unqualified table name was accepted")
	}
	if !strings.Contains(err.Error(), "qualified canonical id") {
		t.Fatalf("error=%q", err)
	}
}

// A message id is a canonical id, so a bare name is refused.
func TestMessageTableRequiresQualifiedMessageID(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		messageHeader+"| stock_short | rejected | x | x |\n")
	if err == nil {
		t.Fatal("an unqualified message id was accepted")
	}
	if !strings.Contains(err.Error(), "qualified canonical id") {
		t.Fatalf("error=%q", err)
	}
}

// An empty table has nothing to display.
func TestMessageTableRefusesEmptyTable(t *testing.T) {
	table := syntax.MarkdownTable{
		Words: []syntax.MarkdownCell{{Text: "messages"}, {Text: "sales.messages"}},
		Header: []syntax.MarkdownCell{
			{Text: "id"}, {Text: "kind"}, {Text: "text@ja"},
		},
	}
	_, err := syntax.ParseMessageTable(table)
	if err == nil {
		t.Fatal("a message table with no rows was accepted")
	}
	if !strings.Contains(err.Error(), "declares no messages") {
		t.Fatalf("error=%q", err)
	}
}

// An unknown mark option is refused rather than ignored.
func TestMessageTableRefusesUnknownMarkOption(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages editible=text@ja -->",
		messageHeader+"| sales.a | rejected | x | x |\n")
	if err == nil {
		t.Fatal("an unknown mark option was accepted")
	}
	if !strings.Contains(err.Error(), `no option named "editible"`) {
		t.Fatalf("error=%q", err)
	}
}

// Several delegated languages are read in the order the mark named them.
func TestMessageTableReadsSeveralDelegatedLanguages(t *testing.T) {
	parsed, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ja,text@en refresh=5m -->",
		messageHeader+"| sales.a | rejected | x | y |\n")
	if err != nil {
		t.Fatalf("two delegated languages were rejected: %v", err)
	}
	if len(parsed.Editable) != 2 || parsed.Editable[0].Language != "ja" || parsed.Editable[1].Language != "en" {
		t.Fatalf("editable=%+v", parsed.Editable)
	}
}

// A refresh that is neither a word nor a positive interval is refused.
func TestMessageTableRefusesBadRefresh(t *testing.T) {
	for _, refresh := range []string{"0m", "5", "5 min", "5x"} {
		_, err := parseMessages(t, "<!-- tei: messages sales.messages editable=text@ja refresh="+refresh+" -->",
			messageHeader+"| sales.a | rejected | x | x |\n")
		if err == nil {
			t.Fatalf("refresh=%q was accepted", refresh)
		}
	}
}

// The same message may carry different numbers of languages per row: a row that
// states one language is not an error, and one that states three is not either,
// as long as the columns exist and each message's own placeholders agree.
func TestMessageTableAllowsPerRowLanguageCoverage(t *testing.T) {
	_, err := parseMessages(t, "<!-- tei: messages sales.messages -->",
		"| id | kind | text@ja | text@en | text@ko |\n| --- | --- | --- | --- | --- |\n"+
			"| sales.a | rejected | A | A | |\n"+
			"| sales.b | conflict | B | B | B |\n")
	if err != nil {
		t.Fatalf("per-row language coverage was rejected: %v", err)
	}
}
