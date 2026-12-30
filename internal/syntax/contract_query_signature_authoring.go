package syntax

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database"
)

// parseContractQuerySignatureは、Contract Query名の直後に任意で続くsignature blockを読み取る。
// blockがなければ従来どおり名前だけのQueryを返し、既存Contract sourceとの互換性を保つ。
// blockを明示した場合はtyped signatureとして扱い、空blockをlegacy Queryへ読み替えない。
func (p *Parser) parseContractQuerySignature(name string) (database.QueryContract, error) {
	queryContract := database.QueryContract{Name: name}

	next, err := p.peek()
	if err != nil {
		return queryContract, err
	}
	if next.Kind != TokenLBrace {
		return queryContract, nil
	}
	open, _ := p.next()

	hasResult := false
	for {
		t, err := p.peek()
		if err != nil {
			return queryContract, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}

		switch t.Text {
		case "input":
			_, _ = p.next()
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return queryContract, err
			}
			inputName, err := core.ParseLocalName(nameTok.Text)
			if err != nil {
				return queryContract, p.errAt(nameTok, err.Error())
			}
			if _, err := p.expectText("type"); err != nil {
				return queryContract, err
			}
			typeTok, err := p.expect(TokenIdent)
			if err != nil {
				return queryContract, err
			}
			typeRef, err := core.ParseCanonicalID(typeTok.Text)
			if err != nil {
				return queryContract, p.errAt(typeTok, err.Error())
			}
			input := database.QueryInput{Name: inputName, Type: typeRef}
			// `optional` after the type marks an input the caller may leave out,
			// spelled as on an application Query. It says nothing about how a
			// provider's SQL tests for the omitted value.
			if marker, err := p.peek(); err == nil && marker.Kind == TokenIdent && marker.Text == "optional" {
				_, _ = p.next()
				input.Nullable = true
			}
			queryContract.Inputs = append(queryContract.Inputs, input)

		case "result":
			if hasResult {
				return queryContract, p.errAt(t, "a query signature can define result once")
			}
			hasResult = true
			_, _ = p.next()
			resultTok, err := p.expect(TokenIdent)
			if err != nil {
				return queryContract, err
			}
			queryContract.Result, err = core.ParseCanonicalID(resultTok.Text)
			if err != nil {
				return queryContract, p.errAt(resultTok, err.Error())
			}
			cardinalityTok, err := p.expect(TokenIdent)
			if err != nil {
				return queryContract, err
			}
			cardinality := database.QueryResultCardinality(cardinalityTok.Text)
			if !cardinality.Valid() {
				return queryContract, p.errAt(cardinalityTok, fmt.Sprintf("query result cardinality %q is not defined", cardinalityTok.Text))
			}
			queryContract.ResultCardinality = cardinality

		default:
			return queryContract, p.errAt(t, "a query signature needs input or result")
		}
	}

	if !hasResult {
		return queryContract, p.errAt(open, "a query signature requires result")
	}
	return queryContract, nil
}
