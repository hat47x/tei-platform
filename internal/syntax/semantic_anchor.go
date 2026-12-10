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

// ParseSemanticFileAnchored parses the canonical semantic value with the
// existing parser, then builds a source-side anchor map from the same syntax.
// Physical positions are kept out of semantic.Namespace and its members.
func ParseSemanticFileAnchored(src string) (SemanticAnchored, error) {
	value, err := NewParser(src).ParseSemanticFile()
	if err != nil {
		return SemanticAnchored{}, err
	}
	anchors, err := semanticSubjectAnchors(src, value.ID)
	if err != nil {
		return SemanticAnchored{}, err
	}
	return SemanticAnchored{Value: value, Anchors: anchors}, nil
}

func semanticSubjectAnchors(src string, namespace core.CanonicalID) ([]SubjectAnchor, error) {
	lx := NewLexer(src)
	// Skip the optional semantic format header so the anchor scan starts at the
	// same declaration as the value parser.
	if first, err := peekLexer(lx); err != nil {
		return nil, err
	} else if first.Kind == TokenIdent && first.Text == "formatVersion" {
		if _, err := lx.Next(); err != nil {
			return nil, err
		}
		if _, err := expectLexerIdent(lx, "semantic format version"); err != nil {
			return nil, err
		}
	}
	if _, err := expectLexerText(lx, "namespace"); err != nil {
		return nil, err
	}
	nsTok, err := expectLexerIdent(lx, "semantic namespace")
	if err != nil {
		return nil, err
	}
	if nsTok.Text != string(namespace) {
		return nil, fmt.Errorf("semantic namespace %q does not match parsed namespace %q", nsTok.Text, namespace)
	}
	anchors := []SubjectAnchor{{Kind: "semantic", ID: string(namespace), Anchor: tokenAnchor(nsTok)}}

	for {
		t, err := lx.Next()
		if err != nil {
			return nil, err
		}
		if t.Kind == TokenEOF {
			return anchors, nil
		}
		if t.Kind != TokenIdent {
			return nil, fmt.Errorf("expected semantic declaration at %d:%d, got %q", t.Start.Line, t.Start.Column, t.Text)
		}
		switch t.Text {
		case "type":
			sym, err := expectLexerIdent(lx, "semantic type symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticChildID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-type", ID: string(id), Anchor: tokenAnchor(sym)})
			if _, err := expectLexerText(lx, "from"); err != nil {
				return nil, err
			}
			// The alias names the type it is derived from. That type is
			// declared elsewhere, so the token is a reference to it. The
			// canonical writer cannot tell a type ID from a Data ID by its
			// text, so the anchor records the raw identity and the consumer
			// that resolves it decides the kind.
			underlyingTok, err := expectLexerIdent(lx, "semantic type underlying type")
			if err != nil {
				return nil, err
			}
			underlyingID, err := core.ParseCanonicalID(underlyingTok.Text)
			if err != nil {
				return nil, fmt.Errorf("semantic type underlying type %s: %w", underlyingTok.Text, err)
			}
			anchors = append(anchors, SubjectAnchor{
				Kind:   "semantic-type-underlying",
				ID:     string(underlyingID),
				Anchor: tokenAnchor(underlyingTok),
			})
			// A value-restricted alias ends with `values { "a" "b" }`.
			// The anchor scan only needs the subject identity, so skip the
			// restriction instead of failing the whole Source Index build
			// (the parser reads it; the anchor scanner must not stop here).
			if err := skipSemanticTypeValues(lx); err != nil {
				return nil, err
			}
		case "data":
			sym, err := expectLexerIdent(lx, "semantic data symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticChildID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-data", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic data body"); err != nil {
				return nil, err
			}
			members, err := semanticDataAnchors(lx, id)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, members...)
		case "capability":
			sym, err := expectLexerIdent(lx, "semantic capability symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticCapabilityID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-capability", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic capability body"); err != nil {
				return nil, err
			}
			if err := semanticCapabilityBody(lx, &anchors); err != nil {
				return nil, err
			}
		case "validation":
			sym, err := expectLexerIdent(lx, "semantic validation identity")
			if err != nil {
				return nil, err
			}
			id, err := semanticValidationID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-validation", ID: string(id), Anchor: tokenAnchor(sym)})
			if _, err := expectLexerIdent(lx, "semantic validation kind"); err != nil {
				return nil, err
			}
			if err := expectLexerKind(lx, TokenLBrace, "semantic validation body"); err != nil {
				return nil, err
			}
			// The body names the attribute and relation the rule reads. Those
			// tokens are references to subjects declared elsewhere, not new
			// declarations, so they are recorded as usage anchors. Without them
			// the Source Index knows where an attribute is declared but not
			// where it is used, and a rename plan could not list its use sites.
			if err := semanticValidationBody(lx, id, &anchors); err != nil {
				return nil, err
			}
		case "period":
			sym, err := expectLexerIdent(lx, "semantic period identity")
			if err != nil {
				return nil, err
			}
			id, err := semanticPeriodID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-period", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic period body"); err != nil {
				return nil, err
			}
			if err := skipSemanticPeriodBody(lx); err != nil {
				return nil, err
			}
		case "calendar":
			sym, err := expectLexerIdent(lx, "semantic calendar identity")
			if err != nil {
				return nil, err
			}
			id, err := semanticPeriodID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-calendar", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic calendar body"); err != nil {
				return nil, err
			}
			if err := skipSemanticPeriodBody(lx); err != nil {
				return nil, err
			}
		case "effect-rule":
			sym, err := expectLexerIdent(lx, "semantic effect-rule identity")
			if err != nil {
				return nil, err
			}
			id, err := semanticPeriodID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-effect-rule", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic effect-rule body"); err != nil {
				return nil, err
			}
			if err := semanticEffectRuleBody(lx, &anchors); err != nil {
				return nil, err
			}
		case "run-plan":
			sym, err := expectLexerIdent(lx, "semantic run-plan identity")
			if err != nil {
				return nil, err
			}
			id, err := semanticPeriodID(namespace, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-run-plan", ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic run-plan body"); err != nil {
				return nil, err
			}
			if err := semanticRunPlanBody(lx, &anchors); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected semantic declaration %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}

// skipSemanticTypeValues consumes an optional `values { ... }` restriction
// after a type's underlying type. It reads nothing else: the next token
// belongs to the enclosing namespace or body.
func skipSemanticTypeValues(lx *Lexer) error {
	t, err := peekLexer(lx)
	if err != nil {
		return err
	}
	if t.Kind != TokenIdent || t.Text != "values" {
		return nil
	}
	if _, err := lx.Next(); err != nil {
		return err
	}
	if err := expectLexerKind(lx, TokenLBrace, "semantic type values body"); err != nil {
		return err
	}
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		switch t.Kind {
		case TokenRBrace:
			return nil
		case TokenString:
			// one declared value
		default:
			return fmt.Errorf("unexpected token %q at %d:%d in semantic type values", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}

func semanticDataAnchors(lx *Lexer, dataID core.CanonicalID) ([]SubjectAnchor, error) {
	var anchors []SubjectAnchor
	var pending *Token
	for {
		var t Token
		if pending != nil {
			t = *pending
			pending = nil
		} else {
			next, err := lx.Next()
			if err != nil {
				return nil, err
			}
			t = next
		}
		if t.Kind == TokenRBrace {
			return anchors, nil
		}
		if t.Kind == TokenEOF {
			return nil, fmt.Errorf("unterminated semantic data body")
		}
		if t.Kind != TokenIdent {
			return nil, fmt.Errorf("expected semantic data member at %d:%d, got %q", t.Start.Line, t.Start.Column, t.Text)
		}
		switch t.Text {
		case "attribute":
			sym, err := expectLexerIdent(lx, "semantic attribute symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticChildID(dataID, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-attribute", ID: string(id), Anchor: tokenAnchor(sym)})
			if _, err := expectLexerText(lx, "type"); err != nil {
				return nil, err
			}
			typeTok, err := expectLexerIdent(lx, "semantic attribute type")
			if err != nil {
				return nil, err
			}
			// The type reference token is anchored under its own kind so a typed edit
			// can replace exactly this token. Kind "semantic-attribute" stays the symbol.
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-attribute-type", ID: string(id), Anchor: tokenAnchor(typeTok)})
			optionAnchors, err := semanticAttributeOptionAnchors(lx, id)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, optionAnchors...)
		case "relation":
			sym, err := expectLexerIdent(lx, "semantic relation symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticChildID(dataID, sym.Text)
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-relation", ID: string(id), Anchor: tokenAnchor(sym)})
			if _, err := expectLexerText(lx, "to"); err != nil {
				return nil, err
			}
			// The relation names the Data it points at. That Data is declared
			// elsewhere, so the token is a reference to it, not a second
			// declaration. The canonical writer cannot tell a Data ID from a
			// type ID by its text, so the anchor records the raw identity and
			// the consumer that resolves it decides the kind.
			targetTok, err := expectLexerIdent(lx, "semantic relation target")
			if err != nil {
				return nil, err
			}
			targetID, err := core.ParseCanonicalID(targetTok.Text)
			if err != nil {
				return nil, fmt.Errorf("semantic relation target %s: %w", targetTok.Text, err)
			}
			anchors = append(anchors, SubjectAnchor{
				Kind:   "semantic-relation-target",
				ID:     string(targetID),
				Anchor: tokenAnchor(targetTok),
			})
			if _, err := expectLexerIdent(lx, "semantic relation cardinality"); err != nil {
				return nil, err
			}
			modifier, err := peekLexer(lx)
			if err != nil {
				return nil, err
			}
			if modifier.Kind == TokenIdent && modifier.Text == "on-delete" {
				_, _ = lx.Next()
				if _, err := expectLexerIdent(lx, "semantic relation on-delete policy"); err != nil {
					return nil, err
				}
			}
			next, err := semanticRelationKeys(lx, &anchors)
			if err != nil {
				return nil, err
			}
			pending = &next
		case "candidate-key", "functional-dependency":
			sym, err := expectLexerIdent(lx, "semantic business rule symbol")
			if err != nil {
				return nil, err
			}
			id, err := semanticChildID(dataID, sym.Text)
			if err != nil {
				return nil, err
			}
			kind := "semantic-" + t.Text
			anchors = append(anchors, SubjectAnchor{Kind: kind, ID: string(id), Anchor: tokenAnchor(sym)})
			if err := expectLexerKind(lx, TokenLBrace, "semantic business rule block"); err != nil {
				return nil, err
			}
			if err := semanticBusinessRuleBody(lx, t.Text, &anchors); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected semantic data member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}

// skipSemanticRelationKeysは、relation宣言直後に続く任意個のkey対応（構文はparseSemanticRelationKeysと同じ）を
// Subject Anchorを増やさずに読み飛ばす。key対応はrelation自身の複合キーを表す修飾であり、
// 新しいanchor付きsubjectを導入しないため、attribute/relation/capability/validationと同じ扱いにしない。
// 呼び出し側はこの関数が返す次のsemantic data memberトークンをそのまま処理へ回す。
// semanticRelationKeys walks the key mappings that follow a relation
// declaration and records both attribute tokens as *usage* anchors.
//
// A relation's `key a -> b` names two attributes that are declared elsewhere.
// The value parser reads them into semantic.Relation.Keys (see
// parseSemanticRelationKeys); this pass used to read past them with
// skipSemanticRelationKeys, which discarded both tokens. The Source Index
// therefore knew where an attribute is declared and where a rule reads it, but
// not where a relation joins on it — and a rename of either side of the join
// would have had no use site to update.
//
// The two sides are recorded with the same kind and the same role as a
// validation body's attribute. They are different facts (this is the source of
// the join, this is its target), and the caller can tell them apart by the
// surrounding Source, which the anchor's byte range names exactly.
func semanticRelationKeys(lx *Lexer, anchors *[]SubjectAnchor) (Token, error) {
	for {
		t, err := lx.Next()
		if err != nil {
			return Token{}, err
		}
		if t.Kind != TokenIdent || t.Text != "key" {
			return t, nil
		}
		sourceTok, err := expectLexerIdent(lx, "semantic relation key source attribute")
		if err != nil {
			return Token{}, err
		}
		source, err := core.ParseCanonicalID(sourceTok.Text)
		if err != nil {
			return Token{}, fmt.Errorf("semantic relation key source %s: %w", sourceTok.Text, err)
		}
		if err := expectLexerKind(lx, TokenArrow, "semantic relation key arrow"); err != nil {
			return Token{}, err
		}
		targetTok, err := expectLexerIdent(lx, "semantic relation key target attribute")
		if err != nil {
			return Token{}, err
		}
		target, err := core.ParseCanonicalID(targetTok.Text)
		if err != nil {
			return Token{}, fmt.Errorf("semantic relation key target %s: %w", targetTok.Text, err)
		}
		*anchors = append(*anchors,
			SubjectAnchor{Kind: "semantic-attribute", ID: string(source), Anchor: tokenAnchor(sourceTok), Usage: true},
			SubjectAnchor{Kind: "semantic-attribute", ID: string(target), Anchor: tokenAnchor(targetTok), Usage: true},
		)
	}
}

// semanticCapabilityBody walks a capability body and records the type each
// member names as a *usage* anchor.
//
// A capability's `input <name> <type>`, `output <type>` and
// `outcome <name> <type>` name types that are declared elsewhere. The value
// parser reads them into semantic.Capability.Inputs/Output/Outcomes; this pass
// used to read past them with skipSemanticCapabilityBody, which discarded the
// tokens. The Source Index therefore knew where a type is declared, where a
// rule reads an attribute, where a relation joins on it, and where a business
// rule constrains it — but not where a capability's contract names it.
//
// The parameter and outcome NAMES are local names, not subjects, so they are
// read and discarded; only the type identity becomes an anchor.
//
// The anchor pass mirrors the value parser's grammar rather than a looser one,
// so a source the parser rejects is not accepted by the anchor pass alone.
func semanticCapabilityBody(lx *Lexer, anchors *[]SubjectAnchor) error {
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic capability body")
		}
		if t.Kind != TokenIdent {
			return fmt.Errorf("expected semantic capability member at %d:%d, got %q", t.Start.Line, t.Start.Column, t.Text)
		}
		switch t.Text {
		case "input":
			// The first token is the parameter's local name; it is not a
			// subject, so it is read and dropped.
			if _, err := expectLexerIdent(lx, "semantic capability input name"); err != nil {
				return err
			}
			typeTok, err := expectLexerIdent(lx, "semantic capability input type")
			if err != nil {
				return err
			}
			if err := appendCapabilityTypeAnchor(anchors, typeTok); err != nil {
				return err
			}
		case "output":
			typeTok, err := expectLexerIdent(lx, "semantic capability output type")
			if err != nil {
				return err
			}
			if err := appendCapabilityTypeAnchor(anchors, typeTok); err != nil {
				return err
			}
		case "outcome":
			// The outcome's name is local; its payload type is a subject.
			if _, err := expectLexerIdent(lx, "semantic capability outcome name"); err != nil {
				return err
			}
			payloadTok, err := expectLexerIdent(lx, "semantic capability outcome payload type")
			if err != nil {
				return err
			}
			if err := appendCapabilityTypeAnchor(anchors, payloadTok); err != nil {
				return err
			}
		case "receipt":
			if _, err := expectLexerIdent(lx, "semantic capability receipt"); err != nil {
				return err
			}
		case "detailGuard":
			if _, err := expectLexerIdent(lx, "semantic capability detail guard"); err != nil {
				return err
			}
		case "effect":
			if _, err := expectLexerIdent(lx, "semantic capability effect kind"); err != nil {
				return err
			}
			effectTok, err := expectLexerIdent(lx, "semantic capability effect data type")
			if err != nil {
				return err
			}
			if err := appendCapabilityTypeAnchor(anchors, effectTok); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected semantic capability member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}

// appendCapabilityTypeAnchor records one type a capability names.
//
// A capability's input, output, outcome payload and effect data name a type,
// but the canonical writer cannot tell a type ID from a Data ID by its text. The
// anchor therefore records the identity under a kind of its own, the same way
// an attribute's type reference is recorded under "semantic-attribute-type":
// as a place a typed edit can replace exactly this token, not as a Source
// Index subject.
//
// It is deliberately NOT a Source Index reference. The Source Index carries the
// capability's own declaration and the references the World already declares
// (model locate walks the capability's input/output/outcome edges separately),
// and a subject kind that no command can resolve would be a dead end for a
// reader. The kind names the token's ROLE ("this capability names that
// identity"), and the consumer that resolves it — a typed edit — decides what
// the identity is.
func appendCapabilityTypeAnchor(anchors *[]SubjectAnchor, tok Token) error {
	id, err := core.ParseCanonicalID(tok.Text)
	if err != nil {
		return fmt.Errorf("semantic capability type %s: %w", tok.Text, err)
	}
	*anchors = append(*anchors, SubjectAnchor{
		Kind:   "semantic-capability-type",
		ID:     string(id),
		Anchor: tokenAnchor(tok),
	})
	return nil
}

func skipSemanticValidationBody(lx *Lexer) error {
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic validation body")
		}
		if t.Kind != TokenIdent || (t.Text != "attribute" && t.Text != "relation") {
			return fmt.Errorf("unexpected semantic validation member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
		if _, err := expectLexerIdent(lx, "semantic validation reference"); err != nil {
			return err
		}
	}
}

// semanticValidationBody walks a validation body and records the attribute and
// relation tokens as *usage* anchors.
//
// A usage anchor has Kind "semantic-attribute" or "semantic-relation" like a
// declaration anchor, but it is not where the subject is declared: it is one
// place the rule reads it. The distinction matters to every consumer that asks
// "where is this identifier used", which is what a rename must answer before it
// can claim completeness. Recording only declarations made the Source Index
// answer "declared here" and say nothing about use sites.
//
// The body is a closed surface: `attribute <id>` and `relation <id>`, each at
// most once. The value parser enforces that; this pass mirrors it so the anchor
// set is read from the same tokens the parser accepted rather than from a
// second, looser reading.
func semanticValidationBody(lx *Lexer, ruleID core.CanonicalID, anchors *[]SubjectAnchor) error {
	seen := map[string]bool{}
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic validation body")
		}
		if t.Kind != TokenIdent || (t.Text != "attribute" && t.Text != "relation") {
			return fmt.Errorf("unexpected semantic validation member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
		if seen[t.Text] {
			return fmt.Errorf("%s is declared more than once at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
		seen[t.Text] = true
		refTok, err := expectLexerIdent(lx, "semantic validation reference")
		if err != nil {
			return err
		}
		id, err := core.ParseCanonicalID(refTok.Text)
		if err != nil {
			return fmt.Errorf("semantic validation %s %s: %w", t.Text, refTok.Text, err)
		}
		kind := "semantic-attribute"
		if t.Text == "relation" {
			kind = "semantic-relation"
		}
		*anchors = append(*anchors, SubjectAnchor{Kind: kind, ID: string(id), Anchor: tokenAnchor(refTok), Usage: true})
	}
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

// semanticAttributeOptionAnchors consumes attribute modifiers while retaining
// exact Source positions for declared Role values. These source-side anchors
// do not grant edit/meaning/Host authority; Writer safety remains separate.
func semanticAttributeOptionAnchors(lx *Lexer, id core.CanonicalID) ([]SubjectAnchor, error) {
	var anchors []SubjectAnchor
	for {
		next, err := peekLexer(lx)
		if err != nil {
			return nil, err
		}
		if next.Kind != TokenIdent {
			return anchors, nil
		}
		switch next.Text {
		case "description", "display", "value":
			_, _ = lx.Next()
			if err := expectLexerKind(lx, TokenString, "semantic attribute "+next.Text); err != nil {
				return nil, err
			}
		case "required", "immutable":
			_, _ = lx.Next()
		case "max-length":
			// The width belongs to the attribute, so the anchor pass has to read
			// it even though it carries no subject of its own. Leaving it out
			// made every workspace that states a width fail to load with
			// "unexpected semantic data member", while the semantic parser
			// accepted the same text: the two passes disagreed about the grammar.
			_, _ = lx.Next()
			if err := expectLexerKind(lx, TokenIdent, "semantic attribute max-length"); err != nil {
				return nil, err
			}
		case "role":
			_, _ = lx.Next()
			roleTok, err := expectLexerIdent(lx, "semantic attribute role")
			if err != nil {
				return nil, err
			}
			anchors = append(anchors, SubjectAnchor{Kind: "semantic-attribute-role", ID: string(id), Anchor: tokenAnchor(roleTok)})
		default:
			return anchors, nil
		}
	}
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

// skipSemanticPeriodBody skips the period body. Members are validated by the
// parser; the anchor pass only needs the identity that follows the keyword.
func skipSemanticPeriodBody(lx *Lexer) error {
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic period body")
		}
	}
}

// appendEffectRuleCapabilityAnchor records the capability an effect rule's
// `on capability <id>` or `via capability <id>` names.
//
// The identity is a declared capability, so the anchor is a usage of that
// subject: the Source Index carries it as a RoleUsage reference, and the
// back-reference and rename paths see the effect rule's token the same way
// they see a validation body's attribute reference. The role (trigger or
// delegated) stays readable in the Source's own wording; the index answers
// "this capability is named here".
func appendEffectRuleCapabilityAnchor(anchors *[]SubjectAnchor, tok Token) error {
	id, err := core.ParseCanonicalID(tok.Text)
	if err != nil {
		return fmt.Errorf("semantic effect-rule capability %s: %w", tok.Text, err)
	}
	*anchors = append(*anchors, SubjectAnchor{
		Kind:   "semantic-capability",
		ID:     string(id),
		Anchor: tokenAnchor(tok),
		Usage:  true,
	})
	return nil
}

// appendEffectRuleTypeAnchor records the Data an effect rule's `effect <kind>
// <data>` names. Like the capability anchors it is a usage of a declared
// subject, so the index carries it as a RoleUsage reference.
func appendEffectRuleTypeAnchor(anchors *[]SubjectAnchor, tok Token) error {
	id, err := core.ParseCanonicalID(tok.Text)
	if err != nil {
		return fmt.Errorf("semantic effect-rule data %s: %w", tok.Text, err)
	}
	*anchors = append(*anchors, SubjectAnchor{
		Kind:   "semantic-data",
		ID:     string(id),
		Anchor: tokenAnchor(tok),
		Usage:  true,
	})
	return nil
}

// appendRunPlanReferenceAnchor records one identity a run plan's member names.
// The member keyword decides the declared subject kind, exactly the way
// internal/validation/runplan.go resolves it: `operation` names a capability,
// `key` an attribute, `output` data. The anchor is a usage of that subject, so
// the Source Index carries it as a RoleUsage reference and the back-reference
// and rename paths see the run plan's token the same way they see an effect
// rule's capability reference (#8177).
func appendRunPlanReferenceAnchor(anchors *[]SubjectAnchor, member string, tok Token) error {
	kind := map[string]string{
		"operation": "semantic-capability",
		"key":       "semantic-attribute",
		"output":    "semantic-data",
	}[member]
	id, err := core.ParseCanonicalID(tok.Text)
	if err != nil {
		return fmt.Errorf("semantic run-plan %s %s: %w", member, tok.Text, err)
	}
	*anchors = append(*anchors, SubjectAnchor{
		Kind:   kind,
		ID:     string(id),
		Anchor: tokenAnchor(tok),
		Usage:  true,
	})
	return nil
}

// semanticEffectRuleBody walks an effect-rule body and records the identities
// it names as anchors under role-only kinds.
//
// The value parser reads `on capability <id>` into
// semantic.EffectRule.OnCapability, `effect <kind> <data>` into
// EffectKind/EffectData, and `via capability <id>` into ViaCapability; the
// anchor pass used to walk this body with skipSemanticPeriodBody, which
// discarded every token. The Source Index does not carry effect rules at all
// (internal/index does not walk them), so nothing else records where an
// effect rule names its trigger, its data effect, or the capability it
// delegates to.
//
// The anchor pass mirrors the value parser's grammar rather than a looser one,
// so a source the parser rejects is not accepted by the anchor pass alone.
func semanticEffectRuleBody(lx *Lexer, anchors *[]SubjectAnchor) error {
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic effect-rule body")
		}
		if t.Kind != TokenIdent {
			return fmt.Errorf("expected semantic effect-rule member at %d:%d, got %q", t.Start.Line, t.Start.Column, t.Text)
		}
		switch t.Text {
		case "on":
			if _, err := expectLexerText(lx, "capability"); err != nil {
				return err
			}
			refTok, err := expectLexerIdent(lx, "semantic effect-rule trigger capability")
			if err != nil {
				return err
			}
			if err := appendEffectRuleCapabilityAnchor(anchors, refTok); err != nil {
				return err
			}
		case "stage":
			if _, err := expectLexerIdent(lx, "semantic effect-rule stage"); err != nil {
				return err
			}
		case "effect":
			if _, err := expectLexerIdent(lx, "semantic effect-rule effect kind"); err != nil {
				return err
			}
			dataTok, err := expectLexerIdent(lx, "semantic effect-rule effect data")
			if err != nil {
				return err
			}
			if err := appendEffectRuleTypeAnchor(anchors, dataTok); err != nil {
				return err
			}
		case "via":
			if _, err := expectLexerText(lx, "capability"); err != nil {
				return err
			}
			refTok, err := expectLexerIdent(lx, "semantic effect-rule delegated capability")
			if err != nil {
				return err
			}
			if err := appendEffectRuleCapabilityAnchor(anchors, refTok); err != nil {
				return err
			}
		case "on-failure":
			if _, err := expectLexerIdent(lx, "semantic effect-rule on-failure"); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected semantic effect-rule member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}

// semanticRunPlanBody walks a run-plan body and records the identities its
// `operation`, `key` and `output` members name.
//
// The value parser reads them into semantic.RunPlan.Operations/Key/Outputs;
// the anchor pass used to walk this body with skipSemanticPeriodBody, which
// discarded every token. The Source Index does not carry run plans, so nothing
// else records where a run plan names its operations.
func semanticRunPlanBody(lx *Lexer, anchors *[]SubjectAnchor) error {
	for {
		t, err := lx.Next()
		if err != nil {
			return err
		}
		if t.Kind == TokenRBrace {
			return nil
		}
		if t.Kind == TokenEOF {
			return fmt.Errorf("unterminated semantic run-plan body")
		}
		if t.Kind != TokenIdent {
			return fmt.Errorf("expected semantic run-plan member at %d:%d, got %q", t.Start.Line, t.Start.Column, t.Text)
		}
		switch t.Text {
		case "operation", "key", "output":
			refTok, err := expectLexerIdent(lx, "semantic run-plan reference")
			if err != nil {
				return err
			}
			if err := appendRunPlanReferenceAnchor(anchors, t.Text, refTok); err != nil {
				return err
			}
		case "concurrency", "resume", "autonomy":
			if _, err := expectLexerIdent(lx, "semantic run-plan "+t.Text); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected semantic run-plan member %q at %d:%d", t.Text, t.Start.Line, t.Start.Column)
		}
	}
}
