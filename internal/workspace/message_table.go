package workspace

import (
	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// MessageTable is one message table of a loaded Workspace: the messages a
// source declares, their display kind, and which language texts are delegated
// to the operation.
//
// A message table is not part of the World. The World's fingerprint names
// meanings and their rules; a message's display text is not a business rule,
// and changing a translation must not read as changing the model. Keeping the
// table beside the World is what lets a translation change be reviewed as a
// display change.
//
// A message table is not a translation store. This type records what the design
// declared; it holds no current translated text, no review state, and no
// language fallback result. Reading those belongs to the localization contract
// and the Target at run time.
type MessageTable struct {
	// File is the Workspace-relative path of the document, with slashes.
	File  string
	Sheet core.CanonicalID
	// Refresh is the stated read time of a delegated text. It is empty when
	// no column is delegated, which means every text travels with the
	// application.
	Refresh syntax.SettingRefresh
	// Delegated is true when at least one language text is maintained outside
	// the generated application.
	Delegated bool
	// Languages lists every language column in table order. Editable marks the
	// columns `editable=` delegated.
	Languages []MessageLanguage
	Messages  []MessageDefinition
}

// MessageLanguage is one `text@<language>` column.
type MessageLanguage struct {
	// Tag is the language tag exactly as the header wrote it. It is not
	// normalized here: which tag a display request matches, and which fallback
	// applies, belongs to the language resource contract.
	Tag      string
	Editable bool
}

// MessageDefinition is one declared message.
type MessageDefinition struct {
	ID   core.CanonicalID
	Kind string
	// Texts holds one text per stated language. A language the row does not
	// state is absent, which stays different from an empty text.
	Texts map[string]string

	IDRange    sourceindex.Range
	KindRange  sourceindex.Range
	TextRanges map[string]sourceindex.Range
}

// messageTableOf converts one parsed table into the Load-level declaration.
// It performs no resolution: the syntax reader already checked the placeholder
// contract against itself, so there is nothing left to look up in the World.
func messageTableOf(relative string, table syntax.MessageTableAuthoring) MessageTable {
	out := MessageTable{
		File:      relative,
		Sheet:     table.Sheet,
		Refresh:   table.Refresh,
		Delegated: table.Delegated,
	}
	for _, language := range table.Languages {
		out.Languages = append(out.Languages, MessageLanguage{
			Tag:      language.Language,
			Editable: language.Editable,
		})
	}
	for _, message := range table.Rows {
		definition := MessageDefinition{
			ID:         message.ID,
			Kind:       message.Kind,
			Texts:      map[string]string{},
			IDRange:    sourceRange(message.IDSpan),
			KindRange:  sourceRange(message.KindSpan),
			TextRanges: map[string]sourceindex.Range{},
		}
		for tag, text := range message.Texts {
			definition.Texts[tag] = text
		}
		for tag, span := range message.TextSpans {
			definition.TextRanges[tag] = sourceRange(span)
		}
		out.Messages = append(out.Messages, definition)
	}
	return out
}
