package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Decision section 8.7 reads an absent value under the mapping the declaration
// offers and the rule names, through the implementation that decides the operator.
// The one-record paths honour it; the row-scoped typed paths did not, so a rule
// over a relation answered `undecided` where its declaration promised a value.
//
// The expectations come from that decision, not from the code.
func TestATypedRowScopedAbsentMappingIsReadByTheImplementation(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.every_same_text", Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText, OfEachRow: true},
			{Name: "other", Type: semantic.OperatorInputText, OfEachRow: true, AbsentAs: "empty"},
		},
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
	// Two rows: the first holds the empty text on both columns, the second holds
	// no `other` and is read as the empty text through the mapping.
	rule := semantic.Validation{
		ID: "sales.order_line.codes_match", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Operator: "sales.every_same_text",
		Relation: "sales.order.lines",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: "sales.order_line.external_code", AbsentAs: "empty"},
		},
	}
	source := mappedRowsSource{
		subject: []string{"A", "B"},
		other:   []string{"A", absentText},
	}
	operators := validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{implementation},
	}
	decision, err := validationeval.Decide(rule, source, operators)
	if err != nil {
		t.Fatalf("a declared mapping was refused: %v", err)
	}
	// The second row's other text is absent and becomes the empty text, which is
	// not "B", so the row is a counterexample. The point of the test is that the
	// mapping was read at all: without it the answer would be undecided.
	if decision.Undecided != nil {
		t.Fatalf("a certainly absent row stayed undecided: %q", decision.Undecided.Reason)
	}
	if decision.Result != validationeval.ResultNotSatisfied {
		t.Fatalf("result=%q, want not-satisfied: the mapped empty text differs from B", decision.Result)
	}

	// A row whose column the query did not return is not absent, so the mapping
	// does not apply and the rule stays undecided.
	rule.Inputs[0].AbsentAs = "empty"
	unread := mappedRowsSource{
		subject: []string{"A"},
		other:   []string{unreadText},
	}
	decision, err = validationeval.Decide(rule, unread, operators)
	if err != nil {
		t.Fatalf("an unread row failed the read: %v", err)
	}
	if decision.Undecided == nil {
		t.Fatalf("an unread row was decided: %+v", decision)
	}
}

const (
	absentText = "absent"
	unreadText = "not-fetched"
)

// mappedRowsSource reports the typed columns of one relation. The state of each
// cell is named by the cell's own text so the test asks for what it means.
type mappedRowsSource struct {
	subject []string
	other   []string
}

func (s mappedRowsSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s mappedRowsSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func (s mappedRowsSource) ReadAttempt(core.CanonicalID) (string, bool) { return "one-read", true }

func (s mappedRowsSource) ReadTypedRows(input semantic.OperatorInputDeclaration, relation, attribute core.CanonicalID) (validationeval.TypedRowReading, error) {
	if input.Type != semantic.OperatorInputText {
		return validationeval.TypedRowReading{}, nil
	}
	_ = relation
	var texts []string
	switch attribute {
	case "sales.order_line.item_code":
		texts = s.subject
	case "sales.order_line.external_code":
		texts = s.other
	default:
		return validationeval.TypedRowReading{}, nil
	}
	rows := make([]validationeval.RowValueReading, 0, len(texts))
	for _, text := range texts {
		switch text {
		case absentText:
			rows = append(rows, validationeval.RowValueReading{State: validationeval.ValueNull})
		case unreadText:
			rows = append(rows, validationeval.RowValueReading{State: validationeval.ValueNotFetched})
		default:
			held := text
			rows = append(rows, validationeval.RowValueReading{State: validationeval.ValuePresent,
				Value: semantic.OperatorValue{Text: &held}})
		}
	}
	return validationeval.TypedRowReading{State: validationeval.ValuePresent, Values: rows, Coverage: validationeval.CoverageComplete}, nil
}
