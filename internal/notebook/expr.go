package notebook

// This file is the notebook expression language: a deliberately small,
// side-effect-free grammar for selecting and combining values inside one cell.
// It is not the TEI application DSL and it cannot declare meaning. A cell can
// only read a table, filter or reshape it, compute a number, draw a figure, and
// export what the session already bound. Anything that would change a Workspace
// or a database is outside this grammar.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// exprNode is one parsed expression. The concrete kinds are the whole
// language; there is no extension point that could execute arbitrary code.
type exprNode interface {
	position() int
}

type numberNode struct {
	text string
	pos  int
}

type stringNode struct {
	text string
	pos  int
}

type truthNode struct {
	value bool
	pos   int
}

type nullNode struct{ pos int }

type identNode struct {
	name string
	pos  int
}

type unaryNode struct {
	op      string
	operand exprNode
	pos     int
}

type binaryNode struct {
	op    string
	left  exprNode
	right exprNode
	pos   int
}

// callArg is one argument of a function call. name is set for a named
// argument (`kind="bar"`); alias is set for an aggregate result name
// (`sum(amount) as total`). A notebook expression cannot set both.
type callArg struct {
	name  string
	alias string
	value exprNode
}

type callNode struct {
	name string
	args []callArg
	pos  int
}

func (n *numberNode) position() int { return n.pos }
func (n *stringNode) position() int { return n.pos }
func (n *truthNode) position() int  { return n.pos }
func (n *nullNode) position() int   { return n.pos }
func (n *identNode) position() int  { return n.pos }
func (n *unaryNode) position() int  { return n.pos }
func (n *binaryNode) position() int { return n.pos }
func (n *callNode) position() int   { return n.pos }

// syntaxError reports a token or shape the grammar does not accept. The
// position is a byte offset in the statement; the CLI turns it into a cell
// line and column.
type syntaxError struct {
	pos     int
	message string
}

func (e *syntaxError) Error() string { return e.message }

func syntaxErr(pos int, format string, args ...any) error {
	return &syntaxError{pos: pos, message: fmt.Sprintf(format, args...)}
}

// tokenKind is one lexical class.
type tokenKind int

const (
	tokenEOF tokenKind = iota
	tokenIdent
	tokenNumber
	tokenString
	tokenPunct
)

type token struct {
	kind tokenKind
	text string
	pos  int
}

func (t token) is(text string) bool { return t.text == text }

// lex splits one statement. It keeps positions so an error can name the place
// the reader has to look at, and refuses a character the grammar does not
// carry instead of skipping it.
func lex(source string) ([]token, error) {
	tokens := make([]token, 0, 16)
	index := 0
	for index < len(source) {
		r, size := utf8.DecodeRuneInString(source[index:])
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			index += size
		case r == '#':
			for index < len(source) && source[index] != '\n' {
				index++
			}
		case r == '"' || r == '\'':
			text, next, err := lexString(source, index, r)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{kind: tokenString, text: text, pos: index})
			index = next
		case r >= '0' && r <= '9', r == '.' && index+1 < len(source) && source[index+1] >= '0' && source[index+1] <= '9':
			text, next, err := lexNumber(source, index)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, token{kind: tokenNumber, text: text, pos: index})
			index = next
		case r == '_' || unicode.IsLetter(r):
			start := index
			for index < len(source) {
				next, size := utf8.DecodeRuneInString(source[index:])
				if next == '_' || unicode.IsLetter(next) || unicode.IsDigit(next) {
					index += size
					continue
				}
				break
			}
			tokens = append(tokens, token{kind: tokenIdent, text: source[start:index], pos: start})
		case strings.ContainsRune("()+-*/%,<>=!&|", r):
			op := string(r)
			if index+1 < len(source) {
				pair := source[index : index+2]
				if pair == "==" || pair == "!=" || pair == "<=" || pair == ">=" || pair == "&&" || pair == "||" {
					op = pair
				}
			}
			tokens = append(tokens, token{kind: tokenPunct, text: op, pos: index})
			index += len(op)
		default:
			return nil, syntaxErr(index, "unexpected character %q", r)
		}
	}
	tokens = append(tokens, token{kind: tokenEOF, pos: len(source)})
	return tokens, nil
}

// lexString reads one quoted string. Only the escapes the language documents
// are accepted; an unknown escape would otherwise silently change text.
func lexString(source string, start int, quote rune) (string, int, error) {
	var out strings.Builder
	index := start + 1
	for index < len(source) {
		r, size := utf8.DecodeRuneInString(source[index:])
		if r == quote {
			return out.String(), index + size, nil
		}
		if r != '\\' {
			out.WriteRune(r)
			index += size
			continue
		}
		index += size
		if index >= len(source) {
			return "", 0, syntaxErr(start, "unterminated string")
		}
		escaped, size := utf8.DecodeRuneInString(source[index:])
		switch escaped {
		case '\\':
			out.WriteByte('\\')
		case '"':
			out.WriteByte('"')
		case '\'':
			out.WriteByte('\'')
		case 'n':
			out.WriteByte('\n')
		case 't':
			out.WriteByte('\t')
		case 'r':
			out.WriteByte('\r')
		default:
			return "", 0, syntaxErr(index, "unknown string escape \\%c", escaped)
		}
		index += size
	}
	return "", 0, syntaxErr(start, "unterminated string")
}

// lexNumber reads a decimal literal. An exponent is part of the literal; a
// trailing identifier is refused by the parser, so `1foo` cannot become 1.
func lexNumber(source string, start int) (string, int, error) {
	index := start
	digits := 0
	for index < len(source) && source[index] >= '0' && source[index] <= '9' {
		index++
		digits++
	}
	if index < len(source) && source[index] == '.' {
		index++
		for index < len(source) && source[index] >= '0' && source[index] <= '9' {
			index++
			digits++
		}
	}
	if digits == 0 {
		return "", 0, syntaxErr(start, "malformed number")
	}
	if index < len(source) && (source[index] == 'e' || source[index] == 'E') {
		index++
		if index < len(source) && (source[index] == '+' || source[index] == '-') {
			index++
		}
		exponentDigits := 0
		for index < len(source) && source[index] >= '0' && source[index] <= '9' {
			index++
			exponentDigits++
		}
		if exponentDigits == 0 {
			return "", 0, syntaxErr(start, "malformed number exponent")
		}
	}
	return source[start:index], index, nil
}

// parser is a recursive-descent parser over the token slice. The precedence
// levels are the ones a reader expects from arithmetic and comparisons; there
// is no implicit type conversion.
type parser struct {
	tokens []token
	index  int
}

func parseExpression(source string) (exprNode, error) {
	tokens, err := lex(source)
	if err != nil {
		return nil, err
	}
	p := &parser{tokens: tokens}
	node, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != tokenEOF {
		return nil, syntaxErr(p.peek().pos, "unexpected token %q after expression", p.peek().text)
	}
	return node, nil
}

func (p *parser) peek() token { return p.tokens[p.index] }

func (p *parser) next() token {
	t := p.tokens[p.index]
	if t.kind != tokenEOF {
		p.index++
	}
	return t
}

func (p *parser) isPunct(text string) bool {
	t := p.peek()
	return t.kind == tokenPunct && t.text == text
}
func (p *parser) accept(text string) bool {
	if p.peek().text == text && p.peek().kind == tokenPunct {
		p.index++
		return true
	}
	return false
}

func (p *parser) expect(text string) (token, error) {
	t := p.peek()
	if t.text != text {
		return t, syntaxErr(t.pos, "expected %q, found %q", text, t.text)
	}
	p.index++
	return t, nil
}

func (p *parser) parseOr() (exprNode, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.isPunct("||") {
		op := p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op.text, left: left, right: right, pos: op.pos}
	}
	return left, nil
}

func (p *parser) parseAnd() (exprNode, error) {
	left, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.isPunct("&&") {
		op := p.next()
		right, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op.text, left: left, right: right, pos: op.pos}
	}
	return left, nil
}

func (p *parser) parseComparison() (exprNode, error) {
	left, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	if p.peek().kind == tokenPunct {
		switch p.peek().text {
		case "==", "!=", "<", "<=", ">", ">=":
			op := p.next()
			right, err := p.parseAdditive()
			if err != nil {
				return nil, err
			}
			left = &binaryNode{op: op.text, left: left, right: right, pos: op.pos}
		}
	}
	return left, nil
}

func (p *parser) parseAdditive() (exprNode, error) {
	left, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.isPunct("+") || p.isPunct("-") {
		op := p.next()
		right, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op.text, left: left, right: right, pos: op.pos}
	}
	return left, nil
}

func (p *parser) parseMultiplicative() (exprNode, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.isPunct("*") || p.isPunct("/") || p.isPunct("%") {
		op := p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &binaryNode{op: op.text, left: left, right: right, pos: op.pos}
	}
	return left, nil
}

func (p *parser) parseUnary() (exprNode, error) {
	if p.isPunct("-") || p.isPunct("+") || p.isPunct("!") {
		op := p.next()
		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &unaryNode{op: op.text, operand: operand, pos: op.pos}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (exprNode, error) {
	t := p.peek()
	switch t.kind {
	case tokenNumber:
		p.next()
		if _, err := strconv.ParseFloat(t.text, 64); err != nil {
			return nil, syntaxErr(t.pos, "number %q is out of range", t.text)
		}
		return &numberNode{text: t.text, pos: t.pos}, nil
	case tokenString:
		p.next()
		return &stringNode{text: t.text, pos: t.pos}, nil
	case tokenIdent:
		p.next()
		switch t.text {
		case "true":
			return &truthNode{value: true, pos: t.pos}, nil
		case "false":
			return &truthNode{value: false, pos: t.pos}, nil
		case "null":
			return &nullNode{pos: t.pos}, nil
		}
		if p.isPunct("(") {
			return p.parseCall(t)
		}
		if p.isPunct(".") {
			return nil, syntaxErr(p.peek().pos, "member access is not part of the notebook grammar; name the column as a string instead")
		}
		return &identNode{name: t.text, pos: t.pos}, nil
	case tokenPunct:
		if p.isPunct("(") {
			p.next()
			inner, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(")"); err != nil {
				return nil, err
			}
			return inner, nil
		}
	}
	return nil, syntaxErr(t.pos, "expected a value, found %q", t.text)
}

// parseCall reads one function call. A named argument is `name=value`; an
// aggregate result name is `value as name`. Both name choices are checked by
// the evaluator, which refuses one it does not know.
func (p *parser) parseCall(callee token) (exprNode, error) {
	if _, err := p.expect("("); err != nil {
		return nil, err
	}
	call := &callNode{name: callee.text, pos: callee.pos}
	if p.accept(")") {
		return call, nil
	}
	for {
		if p.peek().kind == tokenIdent && p.index+1 < len(p.tokens) && p.tokens[p.index+1].is("=") {
			name := p.next()
			p.next() // '='
			value, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			call.args = append(call.args, callArg{name: name.text, value: value})
		} else {
			value, err := p.parseOr()
			if err != nil {
				return nil, err
			}
			argument := callArg{value: value}
			if p.peek().kind == tokenIdent && p.peek().text == "as" {
				p.next()
				alias := p.next()
				if alias.kind != tokenIdent {
					return nil, syntaxErr(alias.pos, "expected a result name after 'as'")
				}
				argument.alias = alias.text
			}
			call.args = append(call.args, argument)
		}
		if p.accept(")") {
			return call, nil
		}
		if _, err := p.expect(","); err != nil {
			return nil, err
		}
		// A trailing comma before ')' is refused: it usually means the writer
		// forgot an argument, and guessing would hide that.
		if p.isPunct(")") {
			return nil, syntaxErr(p.peek().pos, "trailing comma in call to %s", callee.text)
		}
	}
}
