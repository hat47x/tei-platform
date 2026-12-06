package messageresolve

import (
	"tei/internal/core"
)

// This file declares the leaf shape of a message table.
//
// The resolver needs only a small part of the Workspace's message-table
// declaration: the sheet name, the language columns and whether each is
// delegated, and the messages with their texts. It does not need the file
// path, the source ranges, or the loader that produced them. Carrying the
// Workspace's own type drags the loader and the syntax parser into every
// generated application that only wants to show a message — including a
// frozen-World build, which must not link them (#6871).
//
// So the resolver speaks in this leaf shape. A caller that has a loaded
// Workspace projects into it with workspace.ProjectMessageTables, which lives
// beside the loader: the loader's shape knows how to become the resolver's
// shape, and the resolver never reaches back for the loader.
//
// The rule this shape keeps: **the display path depends on the loader's
// output shape, never on the loader.**

// Table is the leaf shape of one message table.
type Table struct {
	// Sheet names the table.
	Sheet core.CanonicalID
	// Languages lists every language column in table order. Editable marks the
	// columns the design delegated.
	Languages []Language
	// Messages holds one entry per declared message, in table order.
	Messages []Message
}

// Language is one language column of a Table.
type Language struct {
	// Tag is the language tag exactly as the design wrote it.
	Tag string
	// Editable is true when the design delegated this column's text.
	Editable bool
}

// Message is one declared message of a Table.
type Message struct {
	ID   core.CanonicalID
	Kind string
	// Texts holds one text per stated language. A language the row does not
	// state is absent, which stays different from an empty text.
	Texts map[string]string
}
