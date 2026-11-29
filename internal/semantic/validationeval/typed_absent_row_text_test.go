package validationeval_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// A row that holds no text is read as `empty` on the row-scoped path, the same
// way a record with no text is read on the one-record path (decision section
// 8.7). The expected answer comes from the operator's meaning: every row's text
// equals "A-100", so a row with no text refuses it.
type textRowsSource struct {
	columns map[core.CanonicalID][]validationeval.RowValueReading
}

func (s *textRowsSource) ReadTypedRows(input semantic.OperatorInputDeclaration, relation, attribute core.CanonicalID) (validationeval.TypedRowReading, error) {
	column, ok := s.columns[attribute]
	if !ok {
		return validationeval.TypedRowReading{State: validationeval.ValueNotFetched}, nil
	}
	return validationeval.TypedRowReading{Coverage: validationeval.CoverageComplete, State: validationeval.ValuePresent, Values: column}, nil
}

func (s *textRowsSource) ReadNumber(core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, nil
}

func (s *textRowsSource) ReadRelationKeys(core.CanonicalID, core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, nil
}

func textColumn(values ...string) []validationeval.RowValueReading {
	out := make([]validationeval.RowValueReading, 0, len(values))
	for _, text := range values {
		held := text
		out = append(out, validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Text: &held}})
	}
	return out
}

func TestATextRowAnswersWithTheMappedEmptyText(t *testing.T) {
	contract := semantic.Operator{
		ID: "sales.every_text", Symbol: "every_text",
		Input: semantic.OperatorInputText,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputText, OfEachRow: true, AbsentAs: "empty"},
			{Name: "other", Type: semantic.OperatorInputText},
		},
		RefutesOnSomeRows: true,
	}
	rule := semantic.Validation{
		ID: "sales.order.lines.text_is_a100", Kind: semantic.ValidationOperator,
		Attribute: "sales.order_line.item_code", Relation: "sales.order.lines",
		Operator: "sales.every_text",
		Inputs: []semantic.ValidationInputAssignment{
			{Name: "other", Value: `"A-100"`},
		},
	}
	source := &textRowsSource{columns: map[core.CanonicalID][]validationeval.RowValueReading{
		"sales.order_line.item_code": {
			{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Text: func() *string { s := "A-100"; return &s }()}},
			{State: validationeval.ValueNull},
		},
	}}
	implementations, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: contract.ID, Implementation: "tei.text.every-same-as"}},
		validationeval.BuiltinImplementations(), nil)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	decision, err := validationeval.Decide(rule, source, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: implementations,
	})
	if err != nil {
		t.Fatalf("the rule was refused: %v", err)
	}
	if decision.Result == "" {
		t.Fatalf("the mapped empty text did not reach the implementation: %+v", decision)
	}
}
