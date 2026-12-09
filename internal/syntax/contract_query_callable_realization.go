package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

// ContractQueryCallableRealizationAuthoring is one stored procedure or
// database function realization, read from its authoring document.
type ContractQueryCallableRealizationAuthoring struct {
	Value realization.ContractQueryCallableRealization
}

// ParseContractQueryCallableRealizationAuthoring reads a realization that
// reuses an existing stored procedure or database function.
//
// The block keyword names the form ("stored-procedure" or "database-function")
// and the "procedure"/"function" field names the provider plus the physical
// object. Inputs and result columns are mapped with the same explicit rules as
// the native SQL form; the object body is never read or rewritten here.
func (p *Parser) ParseContractQueryCallableRealizationAuthoring() (ContractQueryCallableRealizationAuthoring, error) {
	var out ContractQueryCallableRealizationAuthoring
	keyword, err := p.next()
	if err != nil {
		return out, err
	}
	switch keyword.Text {
	case "contract-query-stored-procedure-realization":
		out.Value.Form = realization.DBExecutionFormStoredProcedure
	case "contract-query-database-function-realization":
		out.Value.Form = realization.DBExecutionFormDatabaseFunction
	default:
		return out, p.errAt(keyword, "expected contract-query-stored-procedure-realization or contract-query-database-function-realization")
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return out, err
	}

	seenSingleton := map[string]bool{}
	seenInputs := map[core.LocalName]bool{}
	seenParameters := map[string]bool{}
	objectKeyword := "procedure"
	if out.Value.Form == realization.DBExecutionFormDatabaseFunction {
		objectKeyword = "function"
	}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}

		switch t.Text {
		case "database", "contract", "query":
			field, _ := p.next()
			if seenSingleton[field.Text] {
				return out, p.errAt(field, field.Text+" is declared more than once")
			}
			seenSingleton[field.Text] = true
			if err := p.parseContractQueryTargetField(field, &out.Value.Target); err != nil {
				return out, err
			}
		case objectKeyword:
			field, _ := p.next()
			if seenSingleton[field.Text] {
				return out, p.errAt(field, field.Text+" is declared more than once")
			}
			seenSingleton[field.Text] = true
			providerTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, err
			}
			out.Value.Provider = environment.DatabaseProvider(providerTok.Text)
			objectTok, err := p.expect(TokenString)
			if err != nil {
				return out, err
			}
			if strings.TrimSpace(objectTok.Text) == "" {
				return out, p.errAt(objectTok, "callable object name must not be empty")
			}
			callable, err := realization.ParseContractQueryCallable(objectTok.Text)
			if err != nil {
				return out, p.errAt(objectTok, err.Error())
			}
			out.Value.Callable = callable
		case "asset-revision":
			field, _ := p.next()
			if seenSingleton[field.Text] {
				return out, p.errAt(field, field.Text+" is declared more than once")
			}
			seenSingleton[field.Text] = true
			revisionTok, err := p.expect(TokenString)
			if err != nil {
				return out, err
			}
			if strings.TrimSpace(revisionTok.Text) == "" {
				return out, p.errAt(revisionTok, "asset revision must not be empty")
			}
			out.Value.AssetRevision = strings.TrimSpace(revisionTok.Text)
		case "contract-revision":
			field, _ := p.next()
			if seenSingleton[field.Text] {
				return out, p.errAt(field, field.Text+" is declared more than once")
			}
			seenSingleton[field.Text] = true
			revisionTok, err := p.expect(TokenString)
			if err != nil {
				return out, err
			}
			if strings.TrimSpace(revisionTok.Text) == "" {
				return out, p.errAt(revisionTok, "contract revision must not be empty")
			}
			out.Value.ContractRevision = strings.TrimSpace(revisionTok.Text)
		case "result":
			field, _ := p.next()
			if seenSingleton[field.Text] {
				return out, p.errAt(field, field.Text+" is declared more than once")
			}
			seenSingleton[field.Text] = true
			columns, err := p.parseQueryResultColumns()
			if err != nil {
				return out, err
			}
			out.Value.ResultColumns = columns
		case "input":
			if _, err := p.next(); err != nil {
				return out, err
			}
			if err := p.parseContractQueryInputMapping(seenInputs, seenParameters, &out.Value.Inputs); err != nil {
				return out, err
			}
		default:
			return out, p.errAt(t, fmt.Sprintf("expected database, contract, query, %s, asset-revision, contract-revision, input, or result", objectKeyword))
		}
	}

	if !seenSingleton["database"] || !seenSingleton["contract"] || !seenSingleton["query"] {
		return out, fmt.Errorf("%s requires database, contract, and query", keyword.Text)
	}
	if !seenSingleton[objectKeyword] {
		return out, fmt.Errorf("%s requires %s", keyword.Text, objectKeyword)
	}
	if !seenSingleton["result"] {
		return out, fmt.Errorf("%s requires result mapping", keyword.Text)
	}
	if err := p.expectEOF(); err != nil {
		return out, err
	}
	return out, nil
}
