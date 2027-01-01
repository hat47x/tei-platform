package messageresolve

import (
	"fmt"

	"tei/core/identity"
	"tei/internal/settingsop"
)

// This file adds the operation-side text: the current value of a delegated
// language column, as an operator maintains it.
//
// A message table can delegate a language column (`editable=text@ja`). The
// design states the initial text; the operator changes it while the application
// serves. Resolving against the design's texts alone would show the initial
// text forever, which is not what the design meant: it meant the operator owns
// that column.
//
// So a display request needs two answers joined:
//
//   - which language the design says to show (Resolve), and
//   - whether the text for that language is currently delegated.
//
// This file answers the second, and joins the two.
//
// The rule it keeps: **a delegated column's current value replaces the design's
// initial text for that language, and nothing else.** An operator can change
// the Japanese text; the operator cannot add an English text, change the message
// ID, or change the placeholder names. Those stay the design's.
//
// What this file does not do:
//
//   - It does not own the store. It reads through internal/settingsop's
//     interface, so the same store the application already has serves both
//     kinds of operation-owned values.
//   - It does not decide which text a language fallback chooses. Resolve does;
//     this file only substitutes the current value for the language Resolve
//     chose.
//   - It does not approve a text. The generated maintenance surface applies the
//     design's rules when the operator saves.

// Store supplies the current text of a delegated language column.
//
// The key is the sheet, the message ID and the language tag: one delegated
// column is one cell, and the three together name it. A store that keeps the
// operator's texts keyed this way can serve both settings and message texts
// without a second table.
type Store interface {
	// LookupText returns the operator's current text for a delegated column.
	// found is false when the operator has not changed it, which means the
	// design's initial text still applies.
	LookupText(sheet identity.CanonicalID, message identity.CanonicalID, language string) (text string, found bool, err error)
}

// ReviewStore is the optional review-state half of a delegated-text store.
//
// A delegated column can carry two versions of a text: the operator's current
// wording and a pending change that nobody has approved. A store that tracks
// the approval implements this interface; the resolver asks for it when it is
// present and treats every stored text as approved when it is not.
//
// The rule the review state keeps: **an unapproved change never reaches the
// display.** A translation a reviewer has not accepted is a proposal, and
// showing it would present a sentence nobody checked as if it were the answer.
type ReviewStore interface {
	// Approved reports whether the operator's current text for a delegated
	// column has been approved. found is false when the store holds no text for
	// the column, which is the same as approved: nothing pending exists.
	Approved(sheet identity.CanonicalID, message identity.CanonicalID, language string) (approved bool, found bool, err error)
}

// StoreFunc adapts a function to Store.
type StoreFunc func(sheet identity.CanonicalID, message identity.CanonicalID, language string) (string, bool, error)

// LookupText implements Store.
func (f StoreFunc) LookupText(sheet identity.CanonicalID, message identity.CanonicalID, language string) (string, bool, error) {
	return f(sheet, message, language)
}

// The two codes a delegated-text read can fail with live in resolve.go, beside
// the language-resolution codes, because both are reasons a display text could
// not be produced.

// DelegatedText is one delegated column's current text, as the store holds it.
type DelegatedText struct {
	Text string
	// IsDelegated is true when the column is one the design delegated. It is
	// false for a column the design fixed, whose text always comes from the
	// design.
	IsDelegated bool
}

// CurrentText returns the text a display should use for one delegated column.
//
// It answers only for delegated columns. A column the design did not delegate
// is refused, because reading the store for it would let an operator change a
// text the design fixed. The caller resolves the language with Resolve first,
// then asks here for the chosen language's current text.
func CurrentText(tables []Table, sheet identity.CanonicalID, message identity.CanonicalID, language string, store Store) (DelegatedText, error) {
	var table *Table
	for i := range tables {
		if tables[i].Sheet != sheet {
			continue
		}
		if table != nil {
			return DelegatedText{}, &Failure{
				Code: FailureNotDelegated, Sheet: sheet, Message: message, Locale: language,
				Detail: "more than one message table declares this sheet",
			}
		}
		table = &tables[i]
	}
	if table == nil {
		return DelegatedText{}, &Failure{
			Code: FailureNotDelegated, Sheet: sheet, Message: message, Locale: language,
			Detail: "no message table declares this sheet",
		}
	}
	if !delegatedLanguage(table, language) {
		return DelegatedText{}, &Failure{
			Code: FailureNotDelegated, Sheet: sheet, Message: message, Locale: language,
			Detail: "the design did not delegate this language column, so the store must not supply it",
		}
	}
	text, found, err := store.LookupText(sheet, message, language)
	if err != nil {
		// The store's own error text may contain a value. Do not forward it.
		return DelegatedText{}, &Failure{
			Code: FailureReadFailed, Sheet: sheet, Message: message, Locale: language,
			Detail: "the store could not be read",
		}
	}
	if !found {
		// The operator has not changed the text yet, so the design's initial
		// text still applies. That is a valid answer, not an absence.
		return DelegatedText{IsDelegated: true}, nil
	}
	// A store that tracks the approval decides whether the operator's wording
	// may be shown. An unapproved change is a proposal: showing it would
	// present a sentence nobody checked as if it were the answer, so the
	// design's initial text is served instead.
	if review, ok := store.(ReviewStore); ok {
		approved, reviewed, err := review.Approved(sheet, message, language)
		if err != nil {
			return DelegatedText{}, &Failure{
				Code: FailureReadFailed, Sheet: sheet, Message: message, Locale: language,
				Detail: "the review state could not be read",
			}
		}
		if reviewed && !approved {
			return DelegatedText{IsDelegated: true}, nil
		}
	}
	return DelegatedText{Text: text, IsDelegated: true}, nil
}

// delegatedLanguage reports whether the table delegated one language column.
func delegatedLanguage(table *Table, language string) bool {
	for _, column := range table.Languages {
		if column.Tag == language {
			return column.Editable
		}
	}
	return false
}

// DisplayText returns the text one display request should show, substituting
// the operator's current value where the design delegated the column.
//
// It joins the two answers a display needs: which language the design says to
// show, and whether the operator currently owns that language's text. A value
// the operator changed replaces the design's initial text for that language
// only.
func DisplayText(tables []Table, req Request, store Store) (Resolved, error) {
	resolved, err := Resolve(tables, req)
	if err != nil {
		return Resolved{}, err
	}
	if store == nil {
		// No store means every column is the design's. That is a valid answer,
		// not a partial one.
		return resolved, nil
	}
	current, err := CurrentText(tables, req.Sheet, req.Message, resolved.Locale, store)
	if err != nil {
		// A column the design did not delegate is not an error for a display:
		// the design's text is the only one there is, and Resolve already chose
		// it. Only a store that could not be read stops the display, because
		// showing the design's initial text would hide the operator's
		// correction.
		refusal, ok := err.(*Failure)
		if !ok || refusal.Code != FailureNotDelegated {
			return Resolved{}, err
		}
		return resolved, nil
	}
	if current.IsDelegated && current.Text != "" {
		resolved.Text = current.Text
	}
	return resolved, nil
}

// delegatedColumns names the language columns one sheet delegated, in table
// order. A generated maintenance screen reads this rather than guessing from
// the rows.
func delegatedColumns(table *Table) []string {
	var tags []string
	for _, column := range table.Languages {
		if column.Editable {
			tags = append(tags, column.Tag)
		}
	}
	return tags
}

// DelegatedColumnsFor names the delegated language columns of one sheet.
func DelegatedColumnsFor(tables []Table, sheet identity.CanonicalID) ([]string, error) {
	for i := range tables {
		if tables[i].Sheet != sheet {
			continue
		}
		return delegatedColumns(&tables[i]), nil
	}
	return nil, fmt.Errorf("messageresolve: no message table declares sheet %s", sheet)
}

// settingsopSheetStore adapts internal/settingsop's store to this package's.
// The two interfaces differ in arity: a settings value is named by the sheet
// and the setting, a message text by the sheet, the message and the language.
// An application that keeps both in one table prefixes the message texts.
type settingsopSheetStore struct {
	store settingsop.Store
}

// LookupText implements Store by prefixing the message text's key with the
// language, so one store serves both kinds of operation-owned values.
func (s settingsopSheetStore) LookupText(sheet identity.CanonicalID, message identity.CanonicalID, language string) (string, bool, error) {
	return s.store.Lookup(sheet, fmt.Sprintf("%s@%s", message, language))
}
