package syntax

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
)

// This file reads a message table written as a marked Markdown table:
//
//	<!-- tei: messages sales editable=text@ja,text@en refresh=1m -->
//	| id | kind | text@ja | text@en |
//	| --- | --- | --- | --- |
//	| sales.stock-short | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short in stock |
//
// One table declares the messages of one owner. The keys (`id`, `kind`) and the
// set of languages are always design definitions; what `editable=` delegates is
// only the *text* of the named columns. That distinction is the whole point:
//
//   - The identity `id` is what code refers to. Delegating it would let an
//     operational change remove a message the code still asks for.
//   - `kind` decides how the message is shown (rejected, conflict, ...).
//     Delegating it would let the display contract change without a code change.
//   - The set of languages is a design decision: adding a language changes what
//     the application must carry.
//   - The text is what an operator most often needs to fix without a release.
//
// A delegated text is still checked against the design's structure. Two checks
// matter and are performed here:
//
//  1. The placeholder names of a delegated column must be exactly the names the
//     source column states. An operator who drops `{shortage}` from a text
//     would make the shortfall unreportable while the message still renders.
//  2. A delegated column may not be a key column. Declaring `id` editable is
//     refused at the mark, because the parser cannot tell which rows the code
//     refers to once the key can move.
//
// What this file does NOT do:
//   - It does not choose a translation store, generate DDL, generate a
//     maintenance screen, or resolve a language fallback. Those belong to the
//     localization plugin contract and the Target.
//   - It does not admit the table into the canonical meaning model. The result
//     is an authoring candidate.
//   - It does not fetch, generate or approve a translation.
//
// A table with no `editable=` option delegates nothing: every text is a design
// value and changes with the application.

// MessageTableColumnKind classifies one column of a message table.
type MessageTableColumnKind string

const (
	// MessageColumnID is the message identity the code refers to.
	MessageColumnID MessageTableColumnKind = "id"
	// MessageColumnKind is how the message is displayed (rejected, conflict, ...).
	MessageColumnKind MessageTableColumnKind = "kind"
	// MessageColumnText is one language's text. The language tag follows `@`.
	MessageColumnText MessageTableColumnKind = "text"
)

// messageTextColumnPrefix is the prefix of a language column.
const messageTextColumnPrefix = "text@"

// MessageTextColumn is one `text@<language>` column, split into its parts.
type MessageTextColumn struct {
	// Header is the whole header cell as written, for a diagnostic.
	Header string
	// Language is the BCP 47 tag as written after `@`. This reader does not
	// parse or normalize the tag: deciding whether a tag is well formed and
	// which fallback applies belongs to the language resource contract.
	Language string
	// Index is the column's position in the table header.
	Index int
	// Editable reports whether `editable=` names this column.
	Editable bool
}

// MessageRow is one message: its identity, its kind and one text per language.
type MessageRow struct {
	ID   core.CanonicalID
	Kind string
	// Texts maps a language tag to the text as written for that column. A
	// language the row does not fill is absent, which stays different from an
	// empty text: the latter would be a message that renders as nothing.
	Texts map[string]string

	IDSpan    Anchor
	KindSpan  Anchor
	TextSpans map[string]Anchor
}

// MessageTableAuthoring is one parsed message table. Spans are byte ranges of
// the entire document.
type MessageTableAuthoring struct {
	// Sheet is the marked name: the owner of the messages, not a namespace.
	Sheet core.CanonicalID
	// Editable lists the delegated language columns in the order the mark
	// named them.
	Editable []MessageTextColumn
	// Delegated is true when at least one column is delegated. A table with no
	// editable column is entirely design-owned.
	Delegated bool
	Refresh   SettingRefresh
	// Languages lists every `text@<language>` column in table order.
	Languages []MessageTextColumn
	Rows      []MessageRow

	SheetSpan   Anchor
	RefreshSpan Anchor
}

// Message placeholder checking. The syntax of a placeholder is fixed here, not
// imported from a reference implementation, because an authoring Source must be
// rejected the same way whether or not a localization plugin is present.

// messagePlaceholders returns the placeholder names of text and refuses a
// malformed one. The accepted form is `{name}` with an ASCII identifier, which
// is the same shape the standard message reference contract reads.
func messagePlaceholders(text string) (map[string]bool, error) {
	found := map[string]bool{}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '}':
			return nil, fmt.Errorf("unbalanced placeholder: a '}' has no matching '{'")
		case '{':
			end := strings.IndexByte(text[i+1:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unclosed placeholder: '{' has no matching '}'")
			}
			name := text[i+1 : i+1+end]
			if !validMessagePlaceholderName(name) {
				return nil, fmt.Errorf("placeholder {%s} is not a name; a placeholder is {name} with letters, digits and underscores, not starting with a digit", name)
			}
			found[name] = true
			i += end + 1
		}
	}
	return found, nil
}

// validMessagePlaceholderName reports whether name is an ASCII identifier.
func validMessagePlaceholderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '_'):
		default:
			return false
		}
	}
	return true
}

// samePlaceholderSet reports whether two placeholder sets are equal, and names
// the difference when they are not.
func samePlaceholderSet(want, got map[string]bool) (missing, extra []string) {
	for name := range want {
		if !got[name] {
			missing = append(missing, name)
		}
	}
	for name := range got {
		if !want[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return missing, extra
}

// ParseMessageTable reads a marked table as a message declaration. The result
// is a candidate: it is not accepted meaning and carries no authority.
func ParseMessageTable(table MarkdownTable) (MessageTableAuthoring, error) {
	var out MessageTableAuthoring
	markError := func(message string) error {
		return &ParseError{Pos: table.Mark.Start, End: table.Mark.End, Msg: message}
	}
	words := table.Words
	if len(words) == 0 || words[0].Text != "messages" {
		return out, markError("unknown tei mark; a message table is marked <!-- tei: messages <name> [editable=text@<lang>,...] [refresh=<when>] -->")
	}
	if len(words) < 2 {
		return out, markError("a messages mark must name the table it defines")
	}
	sheetWord := words[1]
	if !strings.Contains(sheetWord.Text, ".") {
		return out, cellError(sheetWord, fmt.Sprintf(
			"message table %q is not a qualified canonical id; write it with its namespace, for example sales.messages", sheetWord.Text))
	}
	sheetID, err := core.ParseCanonicalID(sheetWord.Text)
	if err != nil {
		return out, cellError(sheetWord, fmt.Sprintf("the message table name %q is not a canonical id: %v", sheetWord.Text, err))
	}
	out.Sheet, out.SheetSpan = sheetID, sheetWord.Anchor

	// The mark names the columns to delegate. Collect the language tags first;
	// the header decides which of them exist, so a delegated column that is not
	// in the table is refused below rather than silently delegating nothing.
	var editableLanguages []string
	seenOption := map[string]Anchor{}
	for _, word := range words[2:] {
		name, value, hasValue := strings.Cut(word.Text, "=")
		if !hasValue || name == "" {
			return out, cellError(word, fmt.Sprintf(
				"messages mark word %q is not a key=value option; a messages mark takes editable= or refresh=", word.Text))
		}
		if prior, duplicate := seenOption[name]; duplicate {
			return out, cellError(word, fmt.Sprintf(
				"messages mark option %q is written more than once; the first is at %d:%d", name, prior.Start.Line, prior.Start.Column))
		}
		seenOption[name] = word.Anchor
		switch name {
		case "editable":
			if value == "" {
				return out, cellError(word, "editable= names no column; write the language columns to delegate, for example editable=text@ja")
			}
			for _, item := range strings.Split(value, ",") {
				item = strings.TrimSpace(item)
				if !strings.HasPrefix(item, messageTextColumnPrefix) {
					return out, cellError(word, fmt.Sprintf(
						"editable=%q names %q; only a language text column such as %sja can be delegated, because the id and the kind are what the code and the display contract refer to",
						value, item, messageTextColumnPrefix))
				}
				language := strings.TrimPrefix(item, messageTextColumnPrefix)
				if language == "" {
					return out, cellError(word, fmt.Sprintf(
						"editable=%q names no language; write editable=%s<language>, for example editable=%sja",
						value, messageTextColumnPrefix, messageTextColumnPrefix))
				}
				editableLanguages = append(editableLanguages, language)
			}
		case "refresh":
			refresh := SettingRefresh(value)
			if !refresh.Valid() && !settingInterval(refresh) {
				return out, cellError(word, fmt.Sprintf(
					"messages refresh %q is not a refresh; %s", value, settingRefreshHelp))
			}
			out.Refresh, out.RefreshSpan = refresh, word.Anchor
		default:
			return out, cellError(word, fmt.Sprintf(
				"messages mark has no option named %q; a messages mark takes editable= or refresh=", name))
		}
	}
	out.Delegated = len(editableLanguages) > 0
	if out.Delegated && out.Refresh == "" {
		return out, markError(fmt.Sprintf(
			"message table %s delegates the text of a language column, so it must state refresh=: a text maintained after the application is built needs a stated read time",
			out.Sheet))
	}
	if !out.Delegated && out.Refresh != "" {
		return out, settingSpanError(seenOption["refresh"], fmt.Sprintf(
			"message table %s delegates no column, so its texts change with the application; remove refresh= or name the language columns to delegate with editable=",
			out.Sheet))
	}

	// Read the header. A message table needs exactly one id column and one kind
	// column, and at least one text column.
	columns := map[string]int{}
	var idColumn, kindColumn = -1, -1
	for i, header := range table.Header {
		key, ok := messageColumnKey(header.Text)
		if !ok {
			return out, cellError(header, fmt.Sprintf(
				"unknown column %q; a message table has the columns id, kind, and text@<language>", header.Text))
		}
		if prior, duplicate := columns[key]; duplicate {
			return out, cellError(header, fmt.Sprintf(
				"column %q appears more than once; the first is at column %d", header.Text, prior+1))
		}
		columns[key] = i
		switch {
		case key == "id":
			idColumn = i
		case key == "kind":
			kindColumn = i
		default:
			language := strings.TrimPrefix(header.Text, messageTextColumnPrefix)
			out.Languages = append(out.Languages, MessageTextColumn{
				Header: header.Text, Language: language, Index: i,
			})
		}
	}
	if idColumn < 0 {
		return out, markError(`a message table needs the column "id"`)
	}
	if kindColumn < 0 {
		return out, markError(`a message table needs the column "kind"`)
	}
	if len(out.Languages) == 0 {
		return out, markError("a message table needs at least one text@<language> column")
	}
	// Every delegated language must be a column this table actually has. A
	// misspelled tag would otherwise delegate nothing while reading as if it
	// had.
	for _, wanted := range editableLanguages {
		found := false
		for i := range out.Languages {
			if out.Languages[i].Language != wanted {
				continue
			}
			found = true
			out.Languages[i].Editable = true
			out.Editable = append(out.Editable, out.Languages[i])
		}
		if !found {
			return out, settingSpanError(seenOption["editable"], fmt.Sprintf(
				"editable= names language %q, but the table has no %s%s column", wanted, messageTextColumnPrefix, wanted))
		}
	}

	cell := func(row []MarkdownCell, index int) (MarkdownCell, bool) {
		if index < 0 || index >= len(row) {
			return MarkdownCell{}, false
		}
		return row[index], true
	}
	seen := map[core.CanonicalID]Anchor{}
	for _, row := range table.Rows {
		idCell, _ := cell(row, idColumn)
		kindCell, _ := cell(row, kindColumn)
		if idCell.Text == "" {
			return out, cellError(idCell, "the id cell is empty; every row names one message")
		}
		if !strings.Contains(idCell.Text, ".") {
			return out, cellError(idCell, fmt.Sprintf(
				"message id %q is not a qualified canonical id; write it with its namespace", idCell.Text))
		}
		id, err := core.ParseCanonicalID(idCell.Text)
		if err != nil {
			return out, cellError(idCell, fmt.Sprintf("message id %q is not a canonical id: %v", idCell.Text, err))
		}
		if prior, duplicate := seen[id]; duplicate {
			return out, cellError(idCell, fmt.Sprintf(
				"message %s is written more than once; the first row is at %d:%d", id, prior.Start.Line, prior.Start.Column))
		}
		seen[id] = idCell.Anchor
		if kindCell.Text == "" {
			return out, cellError(kindCell, fmt.Sprintf("message %s has no kind; an empty cell is not read as a default kind", id))
		}
		message := MessageRow{
			ID: id, Kind: kindCell.Text,
			IDSpan: idCell.Anchor, KindSpan: kindCell.Anchor,
			Texts: map[string]string{},
		}
		if message.TextSpans == nil {
			message.TextSpans = map[string]Anchor{}
		}
		// The source text of each language is the design's. A row that states
		// no text for a language states no message in that language, which the
		// language fallback contract decides about; it is not an empty text.
		for _, language := range out.Languages {
			textCell, present := cell(row, language.Index)
			if !present || textCell.Text == "" {
				continue
			}
			message.Texts[language.Language] = textCell.Text
			message.TextSpans[language.Language] = textCell.Anchor
			if _, err := messagePlaceholders(textCell.Text); err != nil {
				return out, cellError(textCell, fmt.Sprintf(
					"message %s (%s) is not readable as a message: %v", id, language.Language, err))
			}
		}
		out.Rows = append(out.Rows, message)
	}
	if len(out.Rows) == 0 {
		return out, markError(fmt.Sprintf(
			"message table %s declares no messages; a message table with no rows has nothing to display", out.Sheet))
	}

	// The placeholder shape is a design decision, so every language of a
	// message must agree on it. Two languages of one message that name
	// different placeholders would make the same message say something
	// different depending on the display language. Re-reading the texts here
	// is safe: the scan above already proved each one is well formed.
	for _, message := range out.Rows {
		tokens := map[string]map[string]bool{}
		for _, language := range out.Languages {
			text, present := message.Texts[language.Language]
			if !present {
				// The row states no text for this language at all; whether the
				// fallback covers it is the language contract's decision.
				continue
			}
			parsed, _ := messagePlaceholders(text)
			tokens[language.Language] = parsed
		}
		var reference map[string]bool
		referenceLanguage := ""
		// Walk the declared languages in table order so the diagnostic names a
		// stable pair.
		for _, language := range out.Languages {
			parsed, present := tokens[language.Language]
			if !present {
				continue
			}
			if reference == nil {
				reference, referenceLanguage = parsed, language.Language
				continue
			}
			missing, extra := samePlaceholderSet(reference, parsed)
			if len(missing) == 0 && len(extra) == 0 {
				continue
			}
			span := message.TextSpans[language.Language]
			return out, settingSpanError(span, fmt.Sprintf(
				"message %s declares different placeholders in %s and %s; the placeholder names are one design contract, so every language states the same names (missing: %s; extra: %s)",
				message.ID, referenceLanguage, language.Language, messagePlaceholderList(missing), messagePlaceholderList(extra)))
		}
	}
	return out, nil
}

// messageColumnKey returns the canonical key of a header cell: "id", "kind", or
// the whole text@<language> column name. ok is false for a column a message
// table does not have.
func messageColumnKey(header string) (string, bool) {
	switch header {
	case "id", "kind":
		return header, true
	}
	if !strings.HasPrefix(header, messageTextColumnPrefix) {
		return "", false
	}
	if strings.TrimPrefix(header, messageTextColumnPrefix) == "" {
		return "", false
	}
	return header, true
}

// messagePlaceholderList renders a placeholder name list for a diagnostic so
// the reader can tell "no names" from "these names".
func messagePlaceholderList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, "{"+name+"}")
	}
	return strings.Join(parts, ", ")
}
