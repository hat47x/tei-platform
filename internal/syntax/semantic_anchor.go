package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

type SubjectAnchor struct {
	Kind   string
	ID     string
	Anchor Anchor
	// Usage marks a reference to a subject declared elsewhere (for example the
	// attribute a validation rule reads) rather than the subject's own
	// declaration. A declaration anchor answers "where is this defined"; a
	// usage anchor answers "where is it referenced", and a rename needs both.
	// An anchor with Usage=false is a declaration.
	Usage bool
}

type SemanticAnchored struct {
	Value   semantic.Namespace
	Anchors []SubjectAnchor
}

// ParseSemanticFileAnchored parses the canonical semantic value and collects
// the source-side anchor map during that same single parse (Parser.collect).
// Physical positions are kept out of semantic.Namespace and its members.
func ParseSemanticFileAnchored(src string) (SemanticAnchored, error) {
	p := NewParser(src)
	p.collect = true
	value, err := p.ParseSemanticFile()
	if err != nil {
		return SemanticAnchored{}, err
	}
	if p.anchorErr != nil {
		return SemanticAnchored{}, p.anchorErr
	}
	return SemanticAnchored{Value: value, Anchors: p.anchors}, nil
}

// addAnchor records one subject token while the parser reads it. It does
// nothing unless the caller asked for anchors (ParseSemanticFileAnchored).
func (p *Parser) addAnchor(kind string, id core.CanonicalID, tok Token, usage bool) {
	if p.collect {
		p.anchors = append(p.anchors, SubjectAnchor{Kind: kind, ID: string(id), Anchor: tokenAnchor(tok), Usage: usage})
	}
}

// declAnchor records a declaration whose ID is derived from the symbol token
// with the given resolver (semanticChildID, semanticCapabilityID, ...) and
// returns that ID. Without collect it does nothing and returns "".
func (p *Parser) declAnchor(kind string, tok Token, parent core.CanonicalID, resolve func(core.CanonicalID, string) (core.CanonicalID, error)) (core.CanonicalID, error) {
	if !p.collect {
		return "", nil
	}
	id, err := resolve(parent, tok.Text)
	if err != nil {
		return "", err
	}
	p.addAnchor(kind, id, tok, false)
	return id, nil
}

func semanticValidationID(namespace core.CanonicalID, symbol string) (core.CanonicalID, error) {
	if strings.Contains(symbol, ".") {
		id, err := core.ParseCanonicalID(symbol)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(string(id), string(namespace)+".") {
			return "", fmt.Errorf("semantic validation %s does not belong to namespace %s", id, namespace)
		}
		return id, nil
	}
	return semanticChildID(namespace, symbol)
}

func semanticChildID(parent core.CanonicalID, symbol string) (core.CanonicalID, error) {
	segment, err := core.SymbolToSegment(symbol)
	if err != nil {
		return "", err
	}
	return core.ParseCanonicalID(string(parent) + "." + segment)
}

func semanticCapabilityID(namespace core.CanonicalID, symbol string) (core.CanonicalID, error) {
	if strings.Contains(symbol, ".") {
		id, err := core.ParseCanonicalID(symbol)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(string(id), string(namespace)+".") {
			return "", fmt.Errorf("semantic capability %s does not belong to namespace %s", id, namespace)
		}
		return id, nil
	}
	return semanticChildID(namespace, symbol)
}

func tokenAnchor(t Token) Anchor {
	return Anchor{Start: t.Start, End: t.End}
}

func peekLexer(lx *Lexer) (Token, error) {
	off, line, column := lx.off, lx.line, lx.column
	t, err := lx.Next()
	lx.off, lx.line, lx.column = off, line, column
	return t, err
}

func expectLexerText(lx *Lexer, text string) (Token, error) {
	t, err := lx.Next()
	if err != nil {
		return Token{}, err
	}
	if t.Kind != TokenIdent || t.Text != text {
		return Token{}, fmt.Errorf("expected %q at %d:%d, got %q", text, t.Start.Line, t.Start.Column, t.Text)
	}
	return t, nil
}

func expectLexerIdent(lx *Lexer, description string) (Token, error) {
	t, err := lx.Next()
	if err != nil {
		return Token{}, err
	}
	if t.Kind != TokenIdent {
		return Token{}, fmt.Errorf("expected %s at %d:%d, got %q", description, t.Start.Line, t.Start.Column, t.Text)
	}
	return t, nil
}

func expectLexerKind(lx *Lexer, kind TokenKind, description string) error {
	t, err := lx.Next()
	if err != nil {
		return err
	}
	if t.Kind != kind {
		return fmt.Errorf("expected %s at %d:%d, got %q", description, t.Start.Line, t.Start.Column, t.Text)
	}
	return nil
}

// semanticPeriodID resolves a period identity the same way capabilities do.
func semanticPeriodID(namespace core.CanonicalID, symbol string) (core.CanonicalID, error) {
	if strings.Contains(symbol, ".") {
		id, err := core.ParseCanonicalID(symbol)
		if err != nil {
			return "", err
		}
		if !strings.HasPrefix(string(id), string(namespace)+".") {
			return "", fmt.Errorf("period canonical id must belong to the declared semantic namespace")
		}
		return id, nil
	}
	seg, err := core.SymbolToSegment(symbol)
	if err != nil {
		return "", err
	}
	return core.ParseCanonicalID(string(namespace) + "." + seg)
}
