package settingmaint

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/messagedecl"
)

// This file applies the design's rules when an operator saves a delegated
// message text on the generated application's maintenance surface.
//
// The read side is tools/reference-first-web-target/messageresolve: it resolves which language answers
// a request and substitutes a delegated column's current text, consulting the
// review state (an unapproved change never reaches the display). The write side
// is here, because a save without the design's rules would let an operator
// break what the design fixed:
//
//   - Only a language column the design delegated can be written. A fixed
//     column's text is the design's; writing it would let an operator change
//     what the design stated.
//   - A message the sheet does not declare cannot be written, and the key set
//     (which messages exist) is the design's: an operator edits the text of an
//     existing message, never adds or removes one.
//   - The placeholder names of the proposed text must be exactly the names the
//     design's text states. The design doc states this check covers every
//     language of the message, whether or not that language is delegated: the
//     placeholder names are one design contract, so a Japanese save is judged
//     against the same set an English translation must keep.
//   - A malformed placeholder ({name} with letters, digits and underscores, not
//     starting with a digit) is refused where it is written.
//
// What this file does not do:
//
//   - It does not approve. A save lands in the store with the review state the
//     store tracks; an unapproved change never reaches the display
//     (tools/reference-first-web-target/messageresolve refuses to substitute it).
//   - It does not read the store's current text to judge. The judgment is
//     against the design's declaration and the proposed text alone.

// MessageTextRefusal names why a message-text save was refused. The Detail
// names the rule; it may name placeholder names, which are design identifiers,
// but never quotes the proposed text.
type MessageTextRefusal struct {
	Sheet    string
	Message  string
	Language string
	Rule     string
	Detail   string
}

// Error renders the refusal.
func (r *MessageTextRefusal) Error() string {
	return fmt.Sprintf("%s: message %s, language %s in sheet %s: %s",
		r.Rule, r.Message, r.Language, r.Sheet, r.Detail)
}

// placeholderNames extracts the {name} tokens of a text, with the same shape
// the syntax reader enforces at design time: a placeholder is {name} with
// letters, digits and underscores, not starting with a digit. An unbalanced or
// malformed placeholder is an error, so a typo is refused where it is written
// rather than silently changing the placeholder contract.
func placeholderNames(text string) (map[string]bool, error) {
	names := map[string]bool{}
	depth := 0
	start := -1
	for i, r := range text {
		switch r {
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				return nil, fmt.Errorf("unbalanced placeholder: a '}' has no matching '{'")
			}
			depth--
			if depth == 0 {
				name := text[start+1 : i]
				if !validPlaceholderName(name) {
					return nil, fmt.Errorf("placeholder {%s} is not a name; a placeholder is {name} with letters, digits and underscores, not starting with a digit", name)
				}
				names[name] = true
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unclosed placeholder: '{' has no matching '}'")
	}
	return names, nil
}

// validPlaceholderName reports whether name is an ASCII identifier the syntax
// reader accepts at design time.
func validPlaceholderName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case r >= '0' && r <= '9':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// placeholderDiffs renders a placeholder name list for a diagnostic so a
// reviewer can see which names moved without opening the text.
func placeholderDiffs(names map[string]bool) string {
	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)
	return strings.Join(sorted, ", ")
}

// delegatedMessageLanguage reports whether the table delegated one language
// column. A fixed column's text is the design's; the store must not supply it.
func delegatedMessageLanguage(table *messagedecl.Table, language string) bool {
	for _, column := range table.Languages {
		if column.Tag == language {
			return column.Editable
		}
	}
	return false
}

// messageTextDesignSet extracts the placeholder names the design states for
// one message. Every language states the same names — the syntax reader
// refuses a row whose languages disagree at design time — so the first stated
// language's names are the contract. A message with no text at all states no
// contract and cannot be saved against.
func messageTextDesignSet(message *messagedecl.Message) (map[string]bool, error) {
	// Iterate the languages in table order for a stable diagnostic.
	for _, column := range messageTextLanguageOrder(message) {
		if text, ok := message.Texts[column]; ok && text != "" {
			return placeholderNames(text)
		}
	}
	return nil, fmt.Errorf("the message states no text in any language, so the placeholder contract is unknown")
}

// messageTextLanguageOrder lists the languages that have a text, in the order
// the message's map iterates them is not stable, so the design's own column
// order would be better; the table is not at hand here, so the keys are sorted
// for a stable diagnostic.
func messageTextLanguageOrder(message *messagedecl.Message) []string {
	languages := make([]string, 0, len(message.Texts))
	for language := range message.Texts {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	return languages
}

// JudgeMessageText decides whether one delegated message-text save may be
// stored.
//
// The tables are the leaf declarations the startup input carried; the message
// and language name the cell, and text is what the operator proposed. The
// judgment is against the declaration and the proposed text alone.
func JudgeMessageText(tables []messagedecl.Table, sheet core.CanonicalID, message core.CanonicalID, language string, text string) (*MessageTextRefusal, error) {
	definition, refusal := judgeMessageTarget(tables, sheet, message, language)
	if refusal != nil {
		return refusal, nil
	}
	// A malformed placeholder in the proposed text is refused where it is
	// written, with the same shape the design reader enforces.
	proposed, err := placeholderNames(text)
	if err != nil {
		return &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "a placeholder is {name} with letters, digits and underscores",
			Detail: err.Error(),
		}, nil
	}
	// The placeholder names are one design contract across every language of
	// the message, delegated or not: a save that drops or adds a name would
	// make the same message say something the code cannot fill.
	design, err := messageTextDesignSet(definition)
	if err != nil {
		return &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "the screen writes a text the design stated",
			Detail: err.Error(),
		}, nil
	}
	var missing, extra []string
	for name := range design {
		if !proposed[name] {
			missing = append(missing, name)
		}
	}
	for name := range proposed {
		if !design[name] {
			extra = append(extra, name)
		}
	}
	if len(missing) > 0 || len(extra) > 0 {
		detail := ""
		if len(missing) > 0 {
			detail += "dropped: " + placeholderDiffs(mapFromList(missing))
		}
		if len(extra) > 0 {
			if detail != "" {
				detail += "; "
			}
			detail += "added: " + placeholderDiffs(mapFromList(extra))
		}
		return &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "the placeholder names must be the design's",
			Detail: detail,
		}, nil
	}
	return nil, nil
}

// judgeMessageTarget answers whether the screen may write this column at all: a
// declared table, a declared message and a delegated language. A save and an
// approval ask the same question.
func judgeMessageTarget(tables []messagedecl.Table, sheet core.CanonicalID, message core.CanonicalID, language string) (*messagedecl.Message, *MessageTextRefusal) {
	var table *messagedecl.Table
	for i := range tables {
		if tables[i].Sheet != sheet {
			continue
		}
		if table != nil {
			return nil, &MessageTextRefusal{
				Sheet: string(sheet), Message: string(message), Language: language,
				Rule:   "the screen writes one declared table",
				Detail: "more than one message table declares this sheet",
			}
		}
		table = &tables[i]
	}
	if table == nil {
		return nil, &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "the screen writes declared tables only",
			Detail: "no message table declares this sheet",
		}
	}
	var definition *messagedecl.Message
	for i := range table.Messages {
		if table.Messages[i].ID == message {
			definition = &table.Messages[i]
			break
		}
	}
	if definition == nil {
		return nil, &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "the key set is the design's",
			Detail: "the table declares no message with this ID, and an operator cannot add one",
		}
	}
	if !delegatedMessageLanguage(table, language) {
		return nil, &MessageTextRefusal{
			Sheet: string(sheet), Message: string(message), Language: language,
			Rule:   "the screen writes delegated language columns only",
			Detail: "the design did not delegate this language column, so its text is the design's",
		}
	}
	return definition, nil
}

// mapFromList builds a name set for the diagnostic renderer.
func mapFromList(names []string) map[string]bool {
	set := map[string]bool{}
	for _, name := range names {
		set[name] = true
	}
	return set
}
