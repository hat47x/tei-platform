// Package messagedecl declares the leaf shape of a message table.
//
// The display resolver needs only a small part of the Workspace's
// message-table declaration: the sheet name, the language columns and whether
// each is delegated, and the messages with their texts. It does not need the
// file path, the source ranges, or the loader that produced them.
//
// The shape lives in its own package because two sides meet on it from
// opposite directions: the Workspace loader projects into it, and the display
// resolver reads it. Neither side imports the other. That separation is what
// keeps the transport-neutral Operation boundary free of the resolver's
// dependencies: the boundary reaches this package and nothing beyond it, so a
// dependency the resolver needs stays out of every Operation that links the
// loader.
//
// The rule this shape keeps: **the display path depends on the loader's
// output shape, never on the loader.**
package messagedecl

import (
	"tei/core/identity"
)

// Table is the leaf shape of one message table.
type Table struct {
	// Sheet names the table.
	Sheet identity.CanonicalID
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
	ID   identity.CanonicalID
	Kind string
	// Texts holds one text per stated language. A language the row does not
	// state is absent, which stays different from an empty text.
	Texts map[string]string
}
