package syntax

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/realization"
)

// ContractQueryRealizationAuthoring is the result of reading one realization
// authoring document.
//
// Exactly one of SQL and Callable is set. The block keyword selects the form;
// the file path, the directory name and the provider are never used to decide
// which form a document declares.
type ContractQueryRealizationAuthoring struct {
	SQL      *ContractQuerySQLRealizationAuthoring
	Callable *ContractQueryCallableRealizationAuthoring
}

// ParseContractQueryRealizationAuthoring reads one realization authoring
// document. It dispatches on the first keyword so native SQL, stored
// procedure and database function documents can live beside each other in the
// same query-realizations directory.
func (p *Parser) ParseContractQueryRealizationAuthoring() (ContractQueryRealizationAuthoring, error) {
	var out ContractQueryRealizationAuthoring
	first, err := p.peek()
	if err != nil {
		return out, err
	}
	switch first.Text {
	case "contract-query-sql-realization":
		parsed, err := p.ParseContractQuerySQLRealizationAuthoring()
		if err != nil {
			return out, err
		}
		out.SQL = &parsed
		return out, nil
	case "contract-query-stored-procedure-realization", "contract-query-database-function-realization":
		parsed, err := p.ParseContractQueryCallableRealizationAuthoring()
		if err != nil {
			return out, err
		}
		out.Callable = &parsed
		return out, nil
	default:
		return out, p.errAt(first, "expected contract-query-sql-realization, contract-query-stored-procedure-realization, or contract-query-database-function-realization")
	}
}

// parseContractQueryTargetField reads one of the three target identity fields
// (database, contract, query) into the given target. It is shared by every
// realization form so all forms name the same target the same way.
func (p *Parser) parseContractQueryTargetField(field Token, target *realization.ContractQueryTarget) error {
	switch field.Text {
	case "database":
		v, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		id, err := core.ParseCanonicalID(v.Text)
		if err != nil {
			return p.errAt(v, err.Error())
		}
		target.Database = id
	case "contract":
		v, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		id, err := core.ParseCanonicalID(v.Text)
		if err != nil {
			return p.errAt(v, err.Error())
		}
		target.Contract = id
	case "query":
		v, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		name, err := core.ParseLocalName(v.Text)
		if err != nil {
			return p.errAt(v, err.Error())
		}
		target.Query = name
	}
	return nil
}

// parseContractQueryInputMapping reads one "input <contract input> -> <physical
// parameter>" entry. The two names stay separate identities, and a duplicate on
// either side is refused here rather than resolved by order.
func (p *Parser) parseContractQueryInputMapping(seenInputs map[core.LocalName]bool, seenParameters map[string]bool, out *[]realization.ContractQueryInputParameterMapping) error {
	inputTok, err := p.expect(TokenIdent)
	if err != nil {
		return err
	}
	input, err := core.ParseLocalName(inputTok.Text)
	if err != nil {
		return p.errAt(inputTok, err.Error())
	}
	if seenInputs[input] {
		return p.errAt(inputTok, fmt.Sprintf("input %s has a duplicate parameter mapping", input))
	}
	if _, err := p.expect(TokenArrow); err != nil {
		return err
	}
	parameterTok, err := p.expect(TokenIdent)
	if err != nil {
		return err
	}
	if seenParameters[parameterTok.Text] {
		return p.errAt(parameterTok, fmt.Sprintf("physical parameter %q is duplicated", parameterTok.Text))
	}
	seenInputs[input] = true
	seenParameters[parameterTok.Text] = true
	mapping := realization.ContractQueryInputParameterMapping{Input: input, Parameter: parameterTok.Text}
	// A screen may start an input with a date derived from two deployment
	// Settings. This is an optional Draft extension of the existing input line
	// (#6070), not another clause in the Query or a second comparison rule.
	if next, _ := p.peek(); next.Text == "initial" {
		_, _ = p.next()
		if _, err := p.expectText("date"); err != nil {
			return err
		}
		dateTok, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		if _, err := p.expectText("minus"); err != nil {
			return err
		}
		daysTok, err := p.expect(TokenIdent)
		if err != nil {
			return err
		}
		mapping.Initial = &realization.ContractQueryInputInitial{
			DateSetting:         dateTok.Text,
			SubtractDaysSetting: daysTok.Text,
		}
	}
	*out = append(*out, mapping)
	return nil
}
