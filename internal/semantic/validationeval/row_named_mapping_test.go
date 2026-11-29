package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Decision section 8.1's table states that a declaration's `absent as <name>` is
// a name the rule MAY ask for: a value that is absent with the rule naming no
// mapping stays undecided, and only a rule that names the mapping reads it.
//
// The one-record path and the numeric row path already read it that way. The
// row-scoped typed path read the declaration's mapping for a named input the
// rule left unnamed, so one shape answered differently depending on which path
// read it: measured through `tei validate`, a row-scoped text rule whose
// declaration offered `empty` answered satisfied for an absent column although
// the rule never named the mapping, while the same rule over one record stayed
// undecided (#4359).
//
// The expectations below are written from that table, not read from the code.
func TestARowNamedInputReadsOnlyTheMappingTheRuleNames(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.every_same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText, OfEachRow: true},
			{Name: "other", Type: semantic.OperatorInputText, OfEachRow: true, AbsentAs: "empty"},
		},
		RefutesOnSomeRows: true,
	}
	implementation := validationeval.OperatorImplementation{
		Operator: "sales.every_same_text",
		Input:    semantic.OperatorInputText,
		ValueRows: func(rows map[string][]validationeval.RowValueReading) (validationeval.Tri, error) {
			values, others := rows["value"], rows["other"]
			unreadable := false
			for i := range values {
				if values[i].State != validationeval.ValuePresent || others[i].State != validationeval.ValuePresent {
					unreadable = true
					continue
				}
				if *values[i].Value.Text != *others[i].Value.Text {
					return validationeval.TriNo, nil
				}
			}
			if unreadable {
				return validationeval.TriMaybe, nil
			}
			return validationeval.TriYes, nil
		},
		AbsentValue: func(mapping string) (*semantic.OperatorValue, bool) {
			if mapping != "empty" {
				return nil, false
			}
			empty := ""
			return &semantic.OperatorValue{Text: &empty}, true
		},
	}
	operators := validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	}

	// The declaration offers `empty`; the rule names nothing. The absent row
	// must stay undecided rather than be read as the empty text.
	unnamed := semantic.Validation{
		ID: "sales.order_line.codes_match", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.every_same_text",
		Relation: "sales.order.lines",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.external_code"},
		},
	}
	source := rowNamedSource{subject: []string{""}, other: []string{absentRowText}}
	decision, err := validationeval.Decide(unnamed, source, operators)
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Undecided == nil || decision.Undecided.Reason != validationeval.UndecidedValueNull {
		t.Fatalf("a mapping the rule never named was read: %+v", decision)
	}

	// The same rule, naming the mapping the declaration offers, reads the
	// absent row as the empty text, so the row is no longer undecided.
	named := unnamed
	named.Inputs = []semantic.ValidationInputAssignment{
		{Name: "other", Value: "sales.order_line.external_code", AbsentAs: "empty"},
	}
	decision, err = validationeval.Decide(named, source, operators)
	if err != nil {
		t.Fatalf("the named mapping was refused: %v", err)
	}
	if decision.Undecided != nil {
		t.Fatalf("the named mapping was not read: %q", decision.Undecided.Reason)
	}
	if decision.Result != validationeval.ResultSatisfied {
		t.Fatalf("result=%q, want satisfied: the absent column reads as the empty text", decision.Result)
	}
}

const absentRowText = "absent"

// rowNamedSource reports the text columns of one relation. The cell's own text
// names its state so the test asks for what it means.
type rowNamedSource struct {
	subject []string
	other   []string
}

func (s rowNamedSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s rowNamedSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func (s rowNamedSource) ReadAttempt(core.CanonicalID) (string, bool) { return "one-read", true }

func (s rowNamedSource) ReadTypedRows(input semantic.OperatorInputDeclaration, relation, attribute core.CanonicalID) (validationeval.TypedRowReading, error) {
	if input.Type != semantic.OperatorInputText {
		return validationeval.TypedRowReading{}, nil
	}
	var texts []string
	switch attribute {
	case "sales.order_line.item_code":
		texts = s.subject
	case "sales.order_line.external_code":
		texts = s.other
	default:
		return validationeval.TypedRowReading{State: validationeval.ValueNotFetched}, nil
	}
	rows := make([]validationeval.RowValueReading, 0, len(texts))
	for _, text := range texts {
		if text == absentRowText {
			rows = append(rows, validationeval.RowValueReading{State: validationeval.ValueNull})
			continue
		}
		held := text
		rows = append(rows, validationeval.RowValueReading{State: validationeval.ValuePresent,
			Value: semantic.OperatorValue{Text: &held}})
	}
	return validationeval.TypedRowReading{State: validationeval.ValuePresent,
		Coverage: validationeval.CoverageComplete, Values: rows}, nil
}
