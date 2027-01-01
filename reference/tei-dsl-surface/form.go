// Package dslsurface implements a read-only reference for the TEI DSL surface
// described by the P0-4 objective: a paren-elided, Clojure-family reader,
// structural macros, declarative declarations, typed data operations, and a
// shell, all lowered onto the existing semantic candidate types.
//
// The package is a candidate generator, not an acceptance boundary and not a
// second meaning source. Its output is the existing semantic.Namespace type,
// and the shell is a read-only projection of the same declarations.
package dslsurface

import (
	"fmt"
	"strings"
)

// FormKind is the lexical kind of a reader form. The five data kinds
// (symbol, string, number, truth, nil) plus the three collection kinds are the
// whole vocabulary; a keyword is a symbol whose text does not carry a leading
// colon, because the surface treats ':' as a word separator.
type FormKind uint8

const (
	FormSymbol FormKind = iota
	FormString
	FormNumber
	FormTruth
	FormNil
	FormList
	FormVector
	FormMap
)

func (k FormKind) String() string {
	switch k {
	case FormSymbol:
		return "symbol"
	case FormString:
		return "string"
	case FormNumber:
		return "number"
	case FormTruth:
		return "truth"
	case FormNil:
		return "nil"
	case FormList:
		return "list"
	case FormVector:
		return "vector"
	case FormMap:
		return "map"
	default:
		return "unknown"
	}
}

// Span is a half-open byte interval [Start, End) into the decoded source.
type Span struct {
	Start int
	End   int
}

// Form is one reader form. A list produced by indentation has Delim 0; a list
// produced by parentheses has Delim '('. Inline counts the children that were
// written on the same physical line; children after Inline were written on
// more-indented following lines. Lowering reads the head and the inline
// arguments from the same line and the key/value lines from the indented
// children.
type Form struct {
	Kind     FormKind
	Text     string
	Children []Form
	Inline   int
	// File is the exact reader input path when read with ReadFile; empty means
	// the caller supplied in-memory text with no known file identity.
	File   string
	Line   int
	Col    int
	Span   Span
	Indent int
	Delim  byte
}

// SourceRef reports this form's source identity and authored position. The
// path remains empty when the reader received in-memory bytes.
func (f Form) SourceRef() SourceRef {
	return SourceRef{File: f.File, Line: f.Line, Col: f.Col, Span: f.Span}
}

// Atom reports whether the form carries no children.
func (f Form) Atom() bool { return len(f.Children) == 0 }

// Head returns the leading symbol of a list-like form.
func (f Form) Head() (string, bool) {
	if f.Kind != FormList && f.Kind != FormVector && f.Kind != FormMap {
		return "", false
	}
	if len(f.Children) == 0 || f.Children[0].Kind != FormSymbol {
		return "", false
	}
	return f.Children[0].Text, true
}

// LineArgs returns the arguments written on the form's first line.
func (f Form) LineArgs() []Form {
	if f.Inline <= 1 || f.Inline > len(f.Children) {
		return nil
	}
	return f.Children[1:f.Inline]
}

// BlockLines returns the child forms written on more-indented lines.
func (f Form) BlockLines() []Form {
	if f.Inline >= len(f.Children) {
		return nil
	}
	if f.Inline < 1 {
		return f.Children
	}
	return f.Children[f.Inline:]
}

// String renders a form deterministically. It is used in diagnostics and in
// fixture digests; it is not a parser round-trip, because spans and indentation
// are dropped.
func (f Form) String() string {
	switch f.Kind {
	case FormString:
		return fmt.Sprintf("%q", f.Text)
	case FormList, FormVector, FormMap:
		parts := make([]string, 0, len(f.Children))
		for _, c := range f.Children {
			parts = append(parts, c.String())
		}
		open, close := "(", ")"
		switch f.Kind {
		case FormVector:
			open, close = "[", "]"
		case FormMap:
			open, close = "{", "}"
		}
		return open + strings.Join(parts, " ") + close
	default:
		return f.Text
	}
}

// ShortSymbol reports whether the text is a local (dot-free) symbol, which is
// what a data or relation declaration names inside its parent block.
func ShortSymbol(text string) bool { return !strings.Contains(text, ".") }

// ResolveRef resolves a reference written in the surface to a canonical ID.
// Canonical references are taken as written; aliases must have been declared
// with a map form. Anything else is refused rather than guessed.
func (w *Workspace) ResolveRef(text string) (string, bool) {
	if id, ok := w.Aliases[text]; ok {
		return id, true
	}
	if v, ok := parseCanonical(text); ok {
		return v, true
	}
	return "", false
}

func parseCanonical(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	segmentStart := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			segmentStart = false
		case c == '.':
			if segmentStart {
				return "", false
			}
			segmentStart = true
		case c >= '0' && c <= '9', c == '_':
			if segmentStart {
				return "", false
			}
		default:
			return "", false
		}
	}
	if segmentStart {
		return "", false
	}
	return s, true
}

// parseImplementationName parses a selected implementation's name. Unlike a
// canonical ID it may contain hyphens, because the product's shipped
// implementation names do (`tei.number.non-negative`). The name is still
// opaque here: whether a running program carries it is decided at evaluation.
func parseImplementationName(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	segmentStart := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			segmentStart = false
		case c == '.':
			if segmentStart {
				return "", false
			}
			segmentStart = true
		case c >= '0' && c <= '9', c == '_', c == '-':
			if segmentStart {
				return "", false
			}
		default:
			return "", false
		}
	}
	if segmentStart {
		return "", false
	}
	return s, true
}
