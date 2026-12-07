package messageresolve

import (
	"tei/internal/messagedecl"
)

// Table is the leaf shape of one message table. The shape is declared in
// internal/messagedecl, a package both sides meet on: the Workspace loader
// projects into it, and this resolver reads it. Neither side imports the
// other, so a dependency this resolver needs (the language-tag matcher) stays
// out of every transport-neutral Operation that links the loader.
//
// The aliases keep the resolver's public surface reading naturally: a caller
// passes messagedecl tables without naming two packages for one shape.
type Table = messagedecl.Table

// Language is one language column of a Table.
type Language = messagedecl.Language

// Message is one declared message of a Table.
type Message = messagedecl.Message
