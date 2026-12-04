package main

import (
	"io"

	"tei/internal/core"
	"tei/internal/workspace"
)

// messages is a read-only projection of the Workspace's message tables.
//
// It answers one question: which messages does this Workspace declare, how is
// each displayed, which languages are stated, and which language texts are
// maintained outside the generated application. It does not read a current
// translated text, a review state, or a language fallback result. Those belong
// to the localization contract and the Target, so a caller that asked this
// command for the text a user would see would be asking the wrong component.
//
// The projection is target-neutral. It does not run a generator, choose a
// message store, or decide whether a Target can honour the declared refresh.

// messagesValue is the messages result.
type messagesValue struct {
	// Tables is every message table of the Workspace, in Source order.
	Tables []messageTableProjection `json:"tables"`
	// Workspace identifies which Workspace the tables came from. The same
	// message ID may exist in two Workspaces with different texts.
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	// AuthorityLimits states what this projection is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// messageTableProjection is one table as this command reports it.
type messageTableProjection struct {
	Sheet core.CanonicalID `json:"sheet"`
	// Delegated is true when at least one language text is maintained outside
	// the generated application.
	Delegated bool `json:"delegated"`
	// Refresh is the stated read time of a delegated text. It is absent when
	// nothing is delegated.
	Refresh string `json:"refresh,omitempty"`
	// File is the Workspace-relative path of the document that declares it.
	File string `json:"file"`
	// Languages lists every language column in table order.
	Languages []messageLanguageProjection `json:"languages"`
	// Messages lists every declared message.
	Messages []messageProjection `json:"messages"`
}

// messageLanguageProjection is one language column.
type messageLanguageProjection struct {
	// Tag is the language tag exactly as written. It is not normalized: which
	// tag a display request matches belongs to the language resource contract.
	Tag string `json:"tag"`
	// Editable is true when `editable=` delegated this column's texts.
	Editable bool `json:"editable"`
}

// messageProjection is one declared message.
//
// Texts holds the design's source text per language. A language the row does
// not state is a missing key, never an empty string: the two are different
// statements and a caller must be able to tell them apart.
type messageProjection struct {
	ID    core.CanonicalID  `json:"id"`
	Kind  string            `json:"kind"`
	Texts map[string]string `json:"texts"`
}

// messagesAuthorityLimits is the fixed list of what this projection is not.
func messagesAuthorityLimits() []string {
	return []string{
		"declared message structure and source texts only; no current translated text, review state, or language fallback result is read",
		"a message text is a display resource, not a business rule; a text change does not change the World",
		"read-only; this command does not write a message file, choose a translation store, or generate a migration",
		"authoring candidate; a message table is not accepted meaning and carries no Owner acceptance",
		"refresh is a declared read time, not an observation of when the application actually read a text",
	}
}

// messagesJSON serves `tei messages -workspace <dir>`.
func messagesJSON(out io.Writer, workspacePath, worldPath string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "messages", "messages requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "messages", "messages does not accept positional arguments")
	}
	r, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "messages", err)
	}
	tables := make([]messageTableProjection, 0, len(r.MessageTables))
	for _, table := range r.MessageTables {
		projected := messageTableProjection{
			Sheet:     table.Sheet,
			Delegated: table.Delegated,
			Refresh:   string(table.Refresh),
			File:      table.File,
		}
		for _, language := range table.Languages {
			projected.Languages = append(projected.Languages, messageLanguageProjection{
				Tag:      language.Tag,
				Editable: language.Editable,
			})
		}
		for _, message := range table.Messages {
			texts := make(map[string]string, len(message.Texts))
			for tag, text := range message.Texts {
				texts[tag] = text
			}
			projected.Messages = append(projected.Messages, messageProjection{
				ID: message.ID, Kind: message.Kind, Texts: texts,
			})
		}
		tables = append(tables, projected)
	}
	return emitResult(out, resultEnvelope("messages", "", messagesValue{
		Tables:          tables,
		Workspace:       workspaceIdentityPointer(r),
		AuthorityLimits: messagesAuthorityLimits(),
	}), 0)
}
